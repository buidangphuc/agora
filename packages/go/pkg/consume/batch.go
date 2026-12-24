package consume

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
)

// BatchHandler processes every record of one fetch at once, for example one
// bulk write. nil commits the batch. An error wrapped by Permanent dead-letters
// the whole batch and commits. A PartialError dead-letters only the records it
// names and commits. Any other error retries the same batch after
// backoff, without committing, until BatchOptions.MaxAttempts or
// BatchOptions.RetryBudget is reached, then the whole batch is dead-lettered;
// the handler must be idempotent. A panic is recovered and dead-letters the
// batch like Permanent.
//
// The ctx carries a "consume batch" span linked to the span of every record
// (a batch has no single parent). When all records share one valid x-request-id it is
// also set on ctx; otherwise read it from Record.Headers.
type BatchHandler func(ctx context.Context, records []Record) error

// BatchOptions tunes the batch loop. Zero fields take the defaults noted.
type BatchOptions struct {
	DLQTopic string // required; NewBatchConsumer fails when empty
	// MaxPollRecords caps the records of one poll, which is one batch (default
	// 500). Rebalances are blocked while a batch is handled, so the handler
	// time of a batch of MaxPollRecords, plus its retries (bounded by
	// RetryBudget or MaxAttempts), must fit the group's rebalance timeout;
	// otherwise the member is kicked and the batch is redelivered to another
	// member.
	MaxPollRecords int
	MaxAttempts    int           // handler attempts per batch before it is dead-lettered; 0 means no limit
	RetryBudget    time.Duration // retry window from the first failure; 0 means DefaultRetryBudget unless MaxAttempts is set
	BaseBackoff    time.Duration // delay after the first failure, doubling (default 100ms)
	MaxBackoff     time.Duration // backoff ceiling (default 30s)
	Logger         *slog.Logger  // default slog.Default()
	// KeyFP fingerprints record keys for logs; nil uses a random per-process secret.
	KeyFP *kafkax.Fingerprinter
}

// BatchConsumer dispatches each fetched batch from a consumer-group client.
type BatchConsumer struct {
	client  groupClient
	group   string
	handler BatchHandler
	dlq     DLQProducer
	opts    BatchOptions
	scrub   keyScrubber
	retry   retryPolicy
	clock   clock
	state   *brokerState
}

// NewBatchConsumer binds client, which must have auto-commit disabled (as
// kafkax.NewConsumerClient does), to h and dlq. It fails when client, h or dlq
// is nil, BatchOptions.DLQTopic is empty or client has no consumer group (its
// commits would fail).
func NewBatchConsumer(client *kgo.Client, h BatchHandler, dlq DLQProducer, o BatchOptions) (*BatchConsumer, error) {
	group, err := clientGroup(client)
	if err != nil {
		return nil, err
	}
	return newBatchConsumer(client, group, h, dlq, o)
}

func newBatchConsumer(client groupClient, group string, h BatchHandler, dlq DLQProducer, o BatchOptions) (*BatchConsumer, error) {
	switch {
	case h == nil:
		return nil, errors.New("consume: handler is nil")
	case dlq == nil:
		return nil, errors.New("consume: dead-letter producer is nil")
	case o.DLQTopic == "":
		return nil, errors.New("consume: BatchOptions.DLQTopic is required")
	}
	if o.MaxPollRecords <= 0 {
		o.MaxPollRecords = DefaultMaxPollRecords
	}
	if o.BaseBackoff <= 0 {
		o.BaseBackoff = 100 * time.Millisecond
	}
	if o.MaxBackoff <= 0 {
		o.MaxBackoff = 30 * time.Second
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	rp := newRetryPolicy(o.MaxAttempts, o.RetryBudget, o.BaseBackoff, o.MaxBackoff)
	o.MaxAttempts, o.RetryBudget = rp.maxAttempts, rp.budget
	return &BatchConsumer{client: client, group: group, handler: h, dlq: dlq, opts: o, scrub: keyScrubber{fp: orRandomFingerprinter(o.KeyFP)}, retry: rp, clock: clock{}.orDefault(), state: &brokerState{}}, nil
}

// Run polls until ctx is cancelled (it then returns nil) or a batch cannot be
// dead-lettered or committed because of an error that no retry can fix. In that
// case Run returns the error without committing, so a restart in the same group
// delivers the batch again. A broker outage does not end Run; see Consumer.Run.
//
// The offsets of a fetch are committed once, after the whole batch was handled
// or dead-lettered, and rebalances are blocked until then; see Consumer.Run.
func (c *BatchConsumer) Run(ctx context.Context) error {
	defer c.client.AllowRebalance()
	for {
		fetches := c.client.PollRecords(ctx, c.opts.MaxPollRecords)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			return nil
		}
		c.state.fetched(fetches, c.clock.now())
		if err := c.fetch(ctx, fetches); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

// Check reports the state of the broker connection; see Consumer.Check.
func (c *BatchConsumer) Check(ctx context.Context) error {
	return c.state.check(ctx, c.client, c.clock.now())
}

func (c *BatchConsumer) broker() brokerRetry {
	return brokerRetry{log: c.opts.Logger, base: c.opts.BaseBackoff, ceiling: c.opts.MaxBackoff, clock: c.clock, state: c.state}
}

func (c *BatchConsumer) fetch(ctx context.Context, fetches kgo.Fetches) error {
	defer c.client.AllowRebalance()
	if fetchLostGeneration(ctx, c.opts.Logger, fetches) {
		c.opts.Logger.WarnContext(ctx, "consume: generation lost; fetch skipped, records will be redelivered")
		return nil
	}
	var recs []*kgo.Record
	fetches.EachRecord(func(r *kgo.Record) { recs = append(recs, r) })
	if len(recs) == 0 {
		return nil
	}
	if err := c.process(ctx, recs); err != nil {
		return err
	}
	done := handled{}
	for _, r := range recs {
		done.add(r)
	}
	if err := c.broker().commit(ctx, done, c.client); err != nil {
		return fmt.Errorf("consume: commit batch of %d: %w", len(recs), err)
	}
	return nil
}

// process returns nil once the batch is handled or dead-lettered, or an error
// when ctx ends or the dead-letter write fails.
func (c *BatchConsumer) process(ctx context.Context, recs []*kgo.Record) error {
	batch := make([]Record, len(recs))
	for i, r := range recs {
		batch[i] = toRecord(r)
	}
	ctx, span := batchContext(ctx, recs)
	defer span.End()
	var first time.Time
	for attempt := 1; ; attempt++ {
		err := recoverHandler(ctx, c.opts.Logger, c.scrub, recs, func() error { return c.handler(ctx, batch) })
		if err == nil {
			return nil
		}
		var partial PartialError
		if errors.As(err, &partial) {
			return c.deadLetterNamed(ctx, recs, partial, attempt)
		}
		var perm permanentError
		if errors.As(err, &perm) {
			return c.deadLetterAll(ctx, recs, err, stopPermanent, attempt)
		}
		if first.IsZero() {
			first = c.clock.now()
		}
		delay, stop := c.retry.next(attempt, first, c.clock.now())
		if stop != "" {
			return c.deadLetterAll(ctx, recs, err, stop, attempt)
		}
		c.opts.Logger.WarnContext(ctx, "consume: batch handler failed; will retry", "records", len(recs), "attempt", attempt, "key_fps", c.scrub.fingerprints(recs...), "err", scrubbedError(c.scrub.scrub(err.Error(), recs...)))
		if !c.clock.sleep(ctx, delay) {
			return ctx.Err()
		}
	}
}

func (c *BatchConsumer) deadLetterAll(ctx context.Context, recs []*kgo.Record, cause error, reason string, attempts int) error {
	safe := scrubbedError(c.scrub.scrub(cause.Error(), recs...))
	fps := c.scrub.fingerprints(recs...)
	for _, rec := range recs {
		if err := c.deadLetterOne(ctx, recs, rec, safe); err != nil {
			return err
		}
	}
	c.opts.Logger.WarnContext(ctx, "consume: batch dead-lettered", "records", len(recs), "dlq", c.opts.DLQTopic, "key_fps", fps, "reason", reason, "attempts", attempts, "err", safe)
	return nil
}

func (c *BatchConsumer) deadLetterNamed(ctx context.Context, recs []*kgo.Record, partial PartialError, attempts int) error {
	for _, f := range partial {
		if f.Index < 0 || f.Index >= len(recs) {
			return c.deadLetterAll(ctx, recs, fmt.Errorf("handler named record %d of a batch of %d: %w", f.Index, len(recs), partial), stopPermanent, attempts)
		}
	}
	for _, f := range partial {
		rec := recs[f.Index]
		safe := scrubbedError(c.scrub.scrub(fmt.Sprint(f.Err), recs...))
		if err := c.deadLetterOne(ctx, recs, rec, safe); err != nil {
			return err
		}
		c.opts.Logger.WarnContext(ctx, "consume: record of a batch dead-lettered", "topic", rec.Topic, "offset", rec.Offset, "dlq", c.opts.DLQTopic, "key_fp", c.scrub.fp.Of(rec.Key), "attempts", attempts, "err", safe)
	}
	return nil
}

func (c *BatchConsumer) deadLetterOne(ctx context.Context, recs []*kgo.Record, rec *kgo.Record, cause scrubbedError) error {
	derr := c.broker().do(ctx, "dead-letter record", func() error {
		if err := c.dlq.PublishRecord(ctx, deadLetter(c.opts.DLQTopic, c.group, rec, cause)); err != nil {
			return scrubbedWrap{c.scrub.scrub(err.Error(), recs...), err}
		}
		return nil
	}, "topic", rec.Topic, "offset", rec.Offset, "key_fp", c.scrub.fp.Of(rec.Key))
	if derr != nil {
		c.opts.Logger.ErrorContext(ctx, "consume: dead-letter failed", "topic", rec.Topic, "offset", rec.Offset, "key_fp", c.scrub.fp.Of(rec.Key), "key_fps", c.scrub.fingerprints(recs...), "err", derr)
		return fmt.Errorf("consume: dead-letter %s[%d]@%d: %w", rec.Topic, rec.Partition, rec.Offset, derr)
	}
	return nil
}

// batchContext starts a consumer span that links to the span of each record and
// sets the request id when the records agree on one.
func batchContext(ctx context.Context, recs []*kgo.Record) (context.Context, trace.Span) {
	prop := otel.GetTextMapPropagator()
	links := make([]trace.Link, 0, len(recs))
	ids := map[string]struct{}{}
	for _, rec := range recs {
		rc := prop.Extract(context.Background(), kotel.NewRecordCarrier(rec))
		if sc := trace.SpanContextFromContext(rc); sc.IsValid() {
			links = append(links, trace.Link{SpanContext: sc})
		}
		id := headerValue(rec, kafkax.HeaderRequestID)
		if !reqctx.ValidRequestID(id) {
			id = ""
		}
		ids[id] = struct{}{}
	}
	if len(ids) == 1 {
		for id := range ids {
			if id != "" {
				ctx = reqctx.WithRequestID(ctx, id)
			}
		}
	}
	return otel.Tracer("github.com/buidangphuc/agora/packages/go/pkg/consume").Start(ctx, "consume batch",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithLinks(links...),
		trace.WithAttributes(attribute.Int("messaging.batch.message_count", len(recs))))
}
