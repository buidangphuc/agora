package duckdb

import (
	"context"
	"fmt"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

var _ warehouse.ListingEventWriter = (*Writer)(nil)

var insertStockFactsSQL = buildInsertStockFactsSQL()

func buildInsertStockFactsSQL() string {
	names := make([]string, len(warehouse.StockFactsSchema))
	types := make([]string, len(warehouse.StockFactsSchema))
	for i, c := range warehouse.StockFactsSchema {
		names[i], types[i] = c.Name, c.DuckDBType
	}
	return buildInsert(warehouse.StockFactsTableName, names, types)
}

// WriteStockFacts appends the batch in one transaction, idempotent on event_id.
func (w *Writer) WriteStockFacts(ctx context.Context, batch []*warehouse.StockFactRecord) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, insertStockFactsSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare insert stock facts: %w", err)
	}
	defer stmt.Close()

	fresh, err := newRows(ctx, tx, warehouse.StockFactsTableName, batch, func(r *warehouse.StockFactRecord) string { return r.EventID })
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	ingestedAt := w.now().UTC()
	for _, r := range fresh {
		if _, err := stmt.ExecContext(ctx,
			r.EventID, r.ListingID, r.VariantID, int64(r.Stock), r.FullListing, r.OccurredAt.UTC(), ingestedAt,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("insert stock fact %s: %w", r.EventID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit stock facts batch: %w", err)
	}
	return nil
}

var stockCurrentViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %[1]s AS
WITH fact AS (
  SELECT *, left(event_id, length(event_id) - length(variant_id) - 1) AS envelope_id
  FROM %[2]s
), latest_full AS (
  SELECT listing_id, envelope_id
  FROM fact
  WHERE full_listing
  QUALIFY row_number() OVER (PARTITION BY listing_id ORDER BY occurred_at DESC, envelope_id DESC) = 1
), newest AS (
  SELECT listing_id, variant_id, stock, occurred_at
  FROM fact
  QUALIFY row_number() OVER (PARTITION BY listing_id, variant_id ORDER BY occurred_at DESC, event_id DESC) = 1
)
SELECT n.listing_id, n.variant_id, n.stock, n.occurred_at
FROM newest n
WHERE NOT EXISTS (SELECT 1 FROM latest_full l WHERE l.listing_id = n.listing_id)
  OR EXISTS (
    SELECT 1 FROM latest_full l JOIN fact f ON f.listing_id = l.listing_id AND f.envelope_id = l.envelope_id
    WHERE f.listing_id = n.listing_id AND f.variant_id = n.variant_id
  )`, warehouse.StockCurrentViewName, warehouse.StockFactsTableName)

var stockSpellsViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS
WITH fact AS (
  SELECT *, left(event_id, length(event_id) - length(variant_id) - 1) AS envelope_id
  FROM %s
), full_event AS (
  SELECT DISTINCT listing_id, occurred_at, envelope_id
  FROM fact
  WHERE full_listing
), unit AS (
  SELECT DISTINCT listing_id, variant_id
  FROM fact
), absence AS (
  SELECT u.listing_id, u.variant_id, e.occurred_at, e.envelope_id
  FROM full_event e
  JOIN unit u ON u.listing_id = e.listing_id
  WHERE NOT EXISTS (
    SELECT 1 FROM fact f
    WHERE f.listing_id = u.listing_id AND f.variant_id = u.variant_id AND f.envelope_id = e.envelope_id
  )
), timeline AS (
  SELECT listing_id, variant_id, stock, occurred_at, envelope_id FROM fact
  UNION ALL
  SELECT listing_id, variant_id, NULL, occurred_at, envelope_id FROM absence
), ended AS (
  SELECT *, lead(occurred_at) OVER (PARTITION BY listing_id, variant_id ORDER BY occurred_at, envelope_id) AS ended_at
  FROM timeline
)
SELECT listing_id, variant_id, stock, occurred_at AS started_at, ended_at
FROM ended
WHERE stock IS NOT NULL`, warehouse.StockSpellsViewName, warehouse.StockFactsTableName)
