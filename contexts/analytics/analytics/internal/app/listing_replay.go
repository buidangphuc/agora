package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
)

const (
	listingReplayService = "analytics-listing-replay"
	replayRetryTimeout   = 15 * time.Second
	replayPollLimit      = time.Second
	listOffsetsLatest    = -1
	listOffsetsEarliest  = -2
)

func RunListingReplay(ctx context.Context, s config.Settings) (err error) {
	logger := logx.New(s.Runtime, listingReplayService)
	slog.SetDefault(logger)

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("fingerprinter: %w", err)
	}

	var stack lifecycle.Stack
	defer func() {
		if cErr := stack.Close(context.WithoutCancel(ctx)); err == nil && cErr != nil {
			err = cErr
		}
	}()

	w, err := openWarehouse(ctx, s)
	if err != nil {
		return fmt.Errorf("open warehouse: %w", err)
	}
	stack.Push(func(context.Context) error { return w.Close() })

	topic := s.Kafka.ListingTopic
	progress := newReplayProgress(time.Now)
	client, err := newGroupClient(s, &stack, s.Kafka.ListingReplayGroup, []string{topic}, replayGroupOpts(topic, progress)...)
	if err != nil {
		return err
	}

	ends, err := listingReplayRanges(ctx, client, topic)
	if err != nil {
		return err
	}
	progress.track(ends)
	logger.InfoContext(ctx, "listing replay starting", "topic", topic, "group", s.Kafka.ListingReplayGroup, "partitions", len(ends))

	handle := events.NewListingHandler(w, fp, logger)
	brokerAnswers := func(ctx context.Context) error {
		_, err := listOffsets(ctx, client, topic, slices.Collect(maps.Keys(progress.open)), listOffsetsLatest)
		return err
	}
	var replayed int
	for len(progress.open) > 0 {
		n, err := replayPoll(ctx, client, progress, handle)
		if err != nil {
			return err
		}
		replayed += n
		ended, err := progress.ended(ctx, brokerAnswers)
		if err != nil {
			return fmt.Errorf("listing replay: %w", err)
		}
		if ended {
			break
		}
	}
	for part, state := range progress.open {
		logger.WarnContext(ctx, "listing replay ended before the end offset of a partition; no more records came",
			"topic", topic, "partition", part, "last_offset", state.last, "end_offset", state.end)
	}
	logger.InfoContext(ctx, "listing replay finished", "records", replayed)
	return nil
}

func replayGroupOpts(topic string, progress *replayProgress) []kgo.Opt {
	return []kgo.Opt{
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.RetryTimeout(replayRetryTimeout),
		kgo.OnPartitionsAssigned(func(_ context.Context, _ *kgo.Client, parts map[string][]int32) { progress.assign(parts[topic]) }),
		kgo.OnPartitionsRevoked(func(_ context.Context, _ *kgo.Client, parts map[string][]int32) { progress.revoke(parts[topic]) }),
		kgo.OnPartitionsLost(func(_ context.Context, _ *kgo.Client, parts map[string][]int32) { progress.revoke(parts[topic]) }),
	}
}

func replayPoll(ctx context.Context, client *kgo.Client, progress *replayProgress, handle consume.BatchHandler) (int, error) {
	defer client.AllowRebalance()
	pollCtx, cancel := context.WithTimeout(ctx, replayPollLimit)
	defer cancel()
	fetches := client.PollFetches(pollCtx)
	if fetches.IsClientClosed() {
		return 0, errors.New("kafka client closed")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	for _, e := range fetches.Errors() {
		var lost *kgo.ErrGroupSession
		if errors.As(e.Err, &lost) {
			return 0, fmt.Errorf("listing replay lost its group session: %w", e.Err)
		}
		if e.Topic == "" && errors.Is(e.Err, context.DeadlineExceeded) {
			continue
		}
		return 0, fmt.Errorf("fetch %s/%d: %w", e.Topic, e.Partition, e.Err)
	}
	var batch []consume.Record
	fetches.EachRecord(func(r *kgo.Record) {
		if progress.see(r.Partition, r.Offset) {
			batch = append(batch, consume.Record{
				Topic: r.Topic, Partition: r.Partition, Offset: r.Offset, Timestamp: r.Timestamp, Key: r.Key, Value: r.Value,
			})
		}
	})
	if len(batch) == 0 {
		return 0, nil
	}
	var undecodable consume.PartialError
	if err := handle(ctx, batch); err != nil && !errors.As(err, &undecodable) {
		return 0, err
	}
	progress.active()
	return len(batch), nil
}

func listingReplayRanges(ctx context.Context, client *kgo.Client, topic string) (map[int32]int64, error) {
	meta := kmsg.NewPtrMetadataRequest()
	mt := kmsg.NewMetadataRequestTopic()
	mt.Topic = &topic
	meta.Topics = append(meta.Topics, mt)
	mresp, err := meta.RequestWith(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("metadata for %s: %w", topic, err)
	}
	var parts []int32
	for _, t := range mresp.Topics {
		if err := kerr.ErrorForCode(t.ErrorCode); err != nil {
			return nil, fmt.Errorf("metadata for %s: %w", topic, err)
		}
		for _, p := range t.Partitions {
			parts = append(parts, p.Partition)
		}
	}
	ends, err := listOffsets(ctx, client, topic, parts, listOffsetsLatest)
	if err != nil {
		return nil, err
	}
	starts, err := listOffsets(ctx, client, topic, parts, listOffsetsEarliest)
	if err != nil {
		return nil, err
	}
	out := make(map[int32]int64, len(ends))
	for p, end := range ends {
		if end > starts[p] {
			out[p] = end
		}
	}
	return out, nil
}

func listOffsets(ctx context.Context, client *kgo.Client, topic string, parts []int32, ts int64) (map[int32]int64, error) {
	req := kmsg.NewPtrListOffsetsRequest()
	req.ReplicaID = -1
	rt := kmsg.NewListOffsetsRequestTopic()
	rt.Topic = topic
	for _, p := range parts {
		rp := kmsg.NewListOffsetsRequestTopicPartition()
		rp.Partition = p
		rp.Timestamp = ts
		rt.Partitions = append(rt.Partitions, rp)
	}
	req.Topics = append(req.Topics, rt)
	resp, err := req.RequestWith(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("list offsets for %s: %w", topic, err)
	}
	out := make(map[int32]int64, len(parts))
	for _, t := range resp.Topics {
		for _, p := range t.Partitions {
			if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
				return nil, fmt.Errorf("list offsets for %s/%d: %w", topic, p.Partition, err)
			}
			out[p.Partition] = p.Offset
		}
	}
	return out, nil
}
