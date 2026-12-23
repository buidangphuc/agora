package duckdb

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

var addCountersSQL = fmt.Sprintf(
	`INSERT INTO %[1]s (hour, decode_failures, duplicates_skipped) VALUES (?, ?, ?)
ON CONFLICT (hour) DO UPDATE SET
  decode_failures = %[1]s.decode_failures + excluded.decode_failures,
  duplicates_skipped = %[1]s.duplicates_skipped + excluded.duplicates_skipped`,
	warehouse.CountersTableName)

// addCounters upserts the deltas into the UTC hour containing at. All-zero
// deltas write nothing.
func (w *Writer) addCounters(ctx context.Context, at time.Time, decodeFailures, duplicates int64) error {
	if decodeFailures == 0 && duplicates == 0 {
		return nil
	}
	hour := at.UTC().Truncate(time.Hour)
	if _, err := w.db.ExecContext(ctx, addCountersSQL, hour, decodeFailures, duplicates); err != nil {
		return fmt.Errorf("upsert %s: %w", warehouse.CountersTableName, err)
	}
	return nil
}

// RecordDecodeFailures counts n undecodable messages in the hour of at.
func (w *Writer) RecordDecodeFailures(ctx context.Context, at time.Time, n int64) error {
	return w.addCounters(ctx, at, n, 0)
}

func buildInsertSQL() string {
	types := make([]string, len(warehouse.Schema))
	for i, c := range warehouse.Schema {
		types[i] = c.DuckDBType
	}
	return buildIdempotentInsert(warehouse.TableName, warehouse.ColumnNames(), types)
}

// Write appends the batch in one transaction — DuckDB strongly prefers bulk
// appends over per-row autocommit. The whole batch commits or rolls back, so a
// flush is all-or-nothing and the caller can safely commit offsets after nil.
func (w *Writer) Write(ctx context.Context, batch []*warehouse.TrackingRecord) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare insert: %w", err)
	}
	defer stmt.Close()

	var userIDs []string
	for _, r := range batch {
		if r.PrincipalType == "user" {
			userIDs = append(userIDs, r.PrincipalID)
		}
	}
	erased, err := w.tombstones(ctx, tx, distinct(userIDs))
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	ingestedAt := w.now().UTC()
	var inserted int64
	for _, r := range batch {
		props, err := marshalProperties(r.Properties)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		var propsArg, gaClient any = props, r.GaClientID
		principalID, sessionID, anonymousID := r.PrincipalID, r.SessionID, r.AnonymousID
		if pseudo, ok := erased[r.PrincipalID]; ok && r.PrincipalType == "user" {
			principalID, sessionID, anonymousID = pseudo, pseudo, pseudo
			propsArg, gaClient = nil, nil
		}
		res, err := stmt.ExecContext(ctx,
			r.EventID,
			r.EventType,
			r.ListingID,
			sessionID,
			anonymousID,
			r.PagePath,
			r.Referrer,
			int64(r.Position),
			r.SearchQuery,
			r.OccurredAt,
			principalID,
			r.PrincipalType,
			propsArg,
			r.PlacementID,
			r.ImpressionID,
			r.ModelVersion,
			r.Currency,
			r.Value,
			r.Price,
			int64(r.Quantity),
			r.TransactionID,
			r.Coupon,
			r.ItemCategory,
			r.ItemListID,
			r.ItemListName,
			r.EventGroupID,
			r.ShippingTier,
			r.PaymentType,
			ingestedAt,
			gaClient,
			int64(r.ConsentVersion),
			r.ConsentAnalytics,
			r.ConsentMarketing,
			r.ConsentPersonalization,
			r.EventID, // NOT EXISTS dedupe key
		)
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert row %s: %w", r.EventID, err)
		}
		// The anti-join inserts 0 rows for a duplicate event_id.
		if n, rerr := res.RowsAffected(); rerr == nil {
			inserted += n
		} else {
			inserted++ // driver reports nothing: do not invent duplicates
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit batch: %w", err)
	}
	// Counter failures must never block ingestion (analytics-data-quality D1).
	if dup := int64(len(batch)) - inserted; dup > 0 {
		if err := w.addCounters(ctx, ingestedAt, 0, dup); err != nil {
			slog.WarnContext(ctx, "tracking ingest counters not updated", "err", err)
		}
	}
	return nil
}

func marshalProperties(p map[string]string) (string, error) {
	if len(p) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal properties: %w", err)
	}
	return string(b), nil
}
