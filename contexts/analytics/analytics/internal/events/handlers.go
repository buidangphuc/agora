package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

const retryBudget = 25 * time.Second

type BatchSpec struct {
	Topics          []string
	Group           string
	StartAtEarliest bool
	FetchMaxWait    time.Duration
	Options         consume.BatchOptions
}

type RecordSpec struct {
	Topics          []string
	Group           string
	StartAtEarliest bool
	Options         consume.Options
}

func MainOptions(s config.Settings) BatchSpec {
	return BatchSpec{
		Topics:       []string{s.Kafka.AnalyticsTopic, s.Kafka.OrderTopic},
		Group:        s.Kafka.ConsumerGroup,
		FetchMaxWait: time.Duration(s.Batch.FlushIntervalSeconds) * time.Second,
		Options: consume.BatchOptions{
			DLQTopic:       s.Kafka.DLQTopic,
			MaxPollRecords: s.Batch.MaxSize,
			RetryBudget:    retryBudget,
		},
	}
}

func ListingSpec(s config.Settings) BatchSpec {
	return BatchSpec{
		Topics:          []string{s.Kafka.ListingTopic},
		Group:           s.Kafka.ListingConsumerGroup,
		StartAtEarliest: true,
		Options:         consume.BatchOptions{DLQTopic: s.Kafka.ListingDLQTopic, RetryBudget: retryBudget},
	}
}

func EngagementOptions(s config.Settings) RecordSpec {
	return RecordSpec{
		Topics: []string{s.Engagement.EventsTopic},
		Group:  s.Engagement.ConsumerGroup,
		Options: consume.Options{
			DLQTopic:       s.Engagement.DLQTopic,
			MaxPollRecords: 1,
			RetryBudget:    retryBudget,
		},
	}
}

func NewBatchHandler(w warehouse.WarehouseWriter, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.BatchHandler {
	return func(ctx context.Context, records []consume.Record) error {
		var tracking []*warehouse.TrackingRecord
		var facts []*warehouse.OrderFactRecord
		var bad consume.PartialError
		var withoutLines int
		for i, rec := range records {
			tr, okTr, errTr := RecordFromEnvelope(rec.Value)
			if okTr {
				tracking = append(tracking, tr)
				continue
			}
			of, okOf, errOf := OrderFactsFromEnvelope(rec.Value)
			if okOf {
				facts = append(facts, of...)
				continue
			}
			if errors.Is(errOf, ErrCorrectionWithoutLines) {
				withoutLines++
				logger.WarnContext(ctx, "order correction without lines skipped", "key_fp", fp.Of(rec.Key), "err", errOf)
				continue
			}
			if errTr != nil || errOf != nil {
				bad = append(bad, consume.RecordError{Index: i, Err: errors.Join(errTr, errOf)})
				logger.WarnContext(ctx, "decode record failed", "key_fp", fp.Of(rec.Key), "tracking_err", errTr, "order_err", errOf)
				continue
			}
			logger.DebugContext(ctx, "skipping unknown envelope", "key_fp", fp.Of(rec.Key))
		}
		if len(tracking) > 0 {
			if err := w.Write(ctx, tracking); err != nil {
				return fmt.Errorf("write tracking events: %w", err)
			}
		}
		if len(facts) > 0 {
			if err := w.WriteOrderFacts(ctx, facts); err != nil {
				return fmt.Errorf("write order facts: %w", err)
			}
		}
		failures := len(bad) + withoutLines
		if failures == 0 {
			return nil
		}
		if cw, ok := w.(warehouse.IngestCounterWriter); ok {
			if err := cw.RecordDecodeFailures(ctx, time.Now(), int64(failures)); err != nil {
				logger.WarnContext(ctx, "decode failure counter not updated", "err", err)
			}
		}
		if len(bad) == 0 {
			return nil
		}
		return bad
	}
}

func NewListingHandler(w warehouse.ListingEventWriter, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.BatchHandler {
	return func(ctx context.Context, records []consume.Record) error {
		var batch []*warehouse.ListingSellerRecord
		var stock []*warehouse.StockFactRecord
		var bad consume.PartialError
		for i, rec := range records {
			m, ok, errSeller := ListingSellerFromEnvelope(rec.Value)
			facts, _, errStock := StockFactsFromEnvelope(rec.Value)
			if err := errors.Join(errSeller, errStock); err != nil {
				bad = append(bad, consume.RecordError{Index: i, Err: err})
				logger.WarnContext(ctx, "decode listing record failed", "key_fp", fp.Of(rec.Key), "err", err)
				continue
			}
			if ok {
				batch = append(batch, m)
			}
			stock = append(stock, facts...)
		}
		if len(batch) > 0 {
			if err := w.UpsertListingSellers(ctx, batch); err != nil {
				return fmt.Errorf("upsert listing sellers: %w", err)
			}
		}
		if len(stock) > 0 {
			if err := w.WriteStockFacts(ctx, stock); err != nil {
				return fmt.Errorf("write stock facts: %w", err)
			}
		}
		if len(bad) > 0 {
			return bad
		}
		return nil
	}
}

func NewEngagementHandler(w warehouse.EngagementFactWriter, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Handler {
	return func(ctx context.Context, rec consume.Record) error {
		row, err := EngagementFactFromEnvelope(rec.Value)
		if errors.Is(err, ErrUnknownEngagementType) {
			logger.DebugContext(ctx, "engagement event skipped", "key_fp", fp.Of(rec.Key), "err", err)
			return nil
		}
		if err != nil {
			logger.WarnContext(ctx, "engagement record dead-lettered", "key_fp", fp.Of(rec.Key), "err", err)
			return consume.Permanent(fmt.Errorf("%w: %w", ErrDeadLetter, err))
		}
		if err := w.WriteEngagementFacts(ctx, []*warehouse.EngagementFactRecord{row}); err != nil {
			return fmt.Errorf("write engagement fact: %w", err)
		}
		return nil
	}
}
