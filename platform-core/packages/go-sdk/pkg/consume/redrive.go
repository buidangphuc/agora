package consume

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
)

// RedriveOptions tunes Redrive. Zero fields take the defaults noted.
type RedriveOptions struct {
	// TargetTopic receives every record; empty sends each record to the topic
	// named by its dlq-source-topic header.
	TargetTopic string
	// Max stops after that many republished records (default: no limit).
	Max int
	// DryRun republishes and commits nothing; the report counts what a real run
	// would republish.
	DryRun bool
	Logger *slog.Logger // default slog.Default()
	// KeyFP fingerprints record keys for logs; nil uses a random per-process secret.
	KeyFP *kafkax.Fingerprinter
}

// RedriveReport counts the records a Redrive run handled.
type RedriveReport struct {
	Read        int // records read from the dead-letter topic
	Republished int // records published to their target topic
	Skipped     int // records without a target topic, committed but not published
}

// Redrive republishes the records of a dead-letter topic to their source topic.
// client is a consumer-group client on the dead-letter topic built with
// kafkax.NewConsumerClient; Redrive allows its rebalances after each poll.
//
// Each record goes to Options.TargetTopic or, when that is empty, to the topic
// in its dlq-source-topic header, with its key, value and headers except those
// starting with dlq-. A record without a target is skipped and committed.
// Offsets are committed after each polled batch, only for records whose
// republish succeeded, so a publish error returns the report so far and a later
// run reads the failed record again.
//
// Redrive stops when every partition reached the end offset it had at the
// start, when Options.Max records were republished, or when ctx ends (it then
// returns the report and a nil error).
func Redrive(ctx context.Context, client *kgo.Client, producer DLQProducer, o RedriveOptions) (RedriveReport, error) {
	group, err := clientGroup(client)
	if err != nil {
		return RedriveReport{}, err
	}
	if producer == nil {
		return RedriveReport{}, errors.New("consume: redrive producer is nil")
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	defer client.AllowRebalance()
	remaining, err := redrivePending(ctx, client, group)
	if err != nil {
		return RedriveReport{}, err
	}
	r := redriver{client: client, producer: producer, opts: o, scrub: keyScrubber{fp: orRandomFingerprinter(o.KeyFP)}, remaining: remaining}
	for len(r.remaining) > 0 && !r.full() {
		fetches := client.PollRecords(ctx, DefaultMaxPollRecords)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			return r.report, nil
		}
		if fetchLostGeneration(ctx, o.Logger, fetches) {
			client.AllowRebalance()
			continue
		}
		if err := r.batch(ctx, fetches); err != nil {
			if ctx.Err() != nil {
				return r.report, nil
			}
			return r.report, err
		}
	}
	o.Logger.InfoContext(ctx, "consume: redrive finished", "read", r.report.Read, "republished", r.report.Republished, "skipped", r.report.Skipped, "dry_run", o.DryRun)
	return r.report, nil
}

func redrivePending(ctx context.Context, client *kgo.Client, group string) (map[partitionKey]int64, error) {
	topics := client.GetConsumeTopics()
	adm := kadm.NewClient(client)
	ends, err := adm.ListEndOffsets(ctx, topics...)
	if err == nil {
		err = ends.Error()
	}
	if err != nil {
		return nil, fmt.Errorf("consume: redrive end offsets: %w", err)
	}
	starts, err := adm.ListStartOffsets(ctx, topics...)
	if err == nil {
		err = starts.Error()
	}
	if err != nil {
		return nil, fmt.Errorf("consume: redrive start offsets: %w", err)
	}
	committed, err := adm.FetchOffsetsForTopics(ctx, group, topics...)
	if err == nil {
		err = committed.Error()
	}
	if err != nil {
		return nil, fmt.Errorf("consume: redrive committed offsets: %w", err)
	}
	pending := map[partitionKey]int64{}
	ends.Each(func(end kadm.ListedOffset) {
		low := int64(0)
		if s, ok := starts.Lookup(end.Topic, end.Partition); ok {
			low = max(low, s.Offset)
		}
		if c, ok := committed.Lookup(end.Topic, end.Partition); ok {
			low = max(low, c.At)
		}
		if end.Offset > low {
			pending[partitionKey{end.Topic, end.Partition}] = end.Offset
		}
	})
	return pending, nil
}

type redriver struct {
	client    groupClient
	producer  DLQProducer
	opts      RedriveOptions
	scrub     keyScrubber
	remaining map[partitionKey]int64
	report    RedriveReport
}

func (r *redriver) full() bool {
	return r.opts.Max > 0 && r.report.Republished >= r.opts.Max
}

func (r *redriver) batch(ctx context.Context, fetches kgo.Fetches) error {
	defer r.client.AllowRebalance()
	done := handled{}
	var failure error
	iter := fetches.RecordIter()
	for !iter.Done() && ctx.Err() == nil && !r.full() {
		rec := iter.Next()
		k := partitionKey{rec.Topic, rec.Partition}
		end, ok := r.remaining[k]
		if !ok || rec.Offset >= end {
			continue
		}
		r.report.Read++
		if err := r.one(ctx, rec); err != nil {
			failure = err
			break
		}
		done.add(rec)
		if rec.Offset+1 >= end {
			delete(r.remaining, k)
		}
	}
	if r.opts.DryRun {
		return failure
	}
	if err := commitFetch(ctx, r.opts.Logger, done, r.client); err != nil && failure == nil {
		return fmt.Errorf("consume: commit offsets: %w", err)
	}
	return failure
}

func (r *redriver) one(ctx context.Context, rec *kgo.Record) error {
	kfp := r.scrub.fp.Of(rec.Key)
	target := r.opts.TargetTopic
	if target == "" {
		target = headerValue(rec, kafkax.HeaderDLQSourceTopic)
	}
	if target == "" {
		r.report.Skipped++
		r.opts.Logger.WarnContext(ctx, "consume: redrive skipped record without source topic", "topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset, "key_fp", kfp)
		return nil
	}
	if !r.opts.DryRun {
		out := &kgo.Record{Topic: target, Key: rec.Key, Value: rec.Value, Headers: redriveHeaders(rec.Headers)}
		if err := r.producer.PublishRecord(ctx, out); err != nil {
			perr := scrubbedWrap{r.scrub.scrub(err.Error(), rec), err}
			r.opts.Logger.ErrorContext(ctx, "consume: redrive publish failed", "topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset, "target", target, "key_fp", kfp, "err", perr)
			return fmt.Errorf("consume: redrive %s[%d]@%d: %w", rec.Topic, rec.Partition, rec.Offset, perr)
		}
	}
	r.report.Republished++
	r.opts.Logger.DebugContext(ctx, "consume: record redriven", "topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset, "target", target, "key_fp", kfp, "dry_run", r.opts.DryRun)
	return nil
}

func redriveHeaders(in []kgo.RecordHeader) []kgo.RecordHeader {
	out := make([]kgo.RecordHeader, 0, len(in))
	for _, h := range in {
		if !strings.HasPrefix(h.Key, "dlq-") {
			out = append(out, h)
		}
	}
	return out
}
