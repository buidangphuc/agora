package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const stockReportWindow = 720 * time.Hour

//nolint:gosec // only fixed identifiers are interpolated
var stockReportSQL = fmt.Sprintf(`
WITH span AS (
  SELECT CAST(? AS TIMESTAMP) AS window_start, CAST(? AS TIMESTAMP) AS window_end
), unit AS (
  SELECT c.listing_id, c.variant_id, c.stock
  FROM %[1]s c
  JOIN %[2]s ls ON ls.listing_id = c.listing_id
  WHERE ls.seller_id = ? AND ls.status = ?
), fact AS (
  SELECT f.listing_id, f.variant_id, f.stock, f.occurred_at,
    {'at': f.occurred_at, 'id': f.event_id} AS position,
    max({'at': f.occurred_at, 'id': f.event_id}) FILTER (WHERE f.stock > 0) OVER (PARTITION BY f.listing_id, f.variant_id) AS stocked_position
  FROM %[4]s f
  JOIN unit u ON u.listing_id = f.listing_id AND u.variant_id = f.variant_id
), run AS (
  SELECT listing_id, variant_id, min(occurred_at) AS zero_since
  FROM fact
  WHERE stock = 0 AND (stocked_position IS NULL OR position > stocked_position)
  GROUP BY listing_id, variant_id
), age AS (
  SELECT h.listing_id, h.variant_id,
    min(h.started_at) AS known_since,
    CAST(COALESCE(sum(greatest(0,
      epoch_us(least(COALESCE(h.ended_at, span.window_end), span.window_end))
      - epoch_us(greatest(h.started_at, span.window_start))
    )) FILTER (WHERE h.stock = 0), 0) AS BIGINT) AS out_us
  FROM %[3]s h
  JOIN unit u ON u.listing_id = h.listing_id AND u.variant_id = h.variant_id
  CROSS JOIN span
  GROUP BY h.listing_id, h.variant_id
)
SELECT u.listing_id, u.variant_id, u.stock,
  r.zero_since AS out_since,
  a.out_us, a.known_since,
  count(*) OVER () AS units,
  count(*) FILTER (WHERE u.stock = 0) OVER () AS units_out
FROM unit u
JOIN age a ON a.listing_id = u.listing_id AND a.variant_id = u.variant_id
LEFT JOIN run r ON r.listing_id = u.listing_id AND r.variant_id = u.variant_id
ORDER BY u.stock <> 0, out_since, u.stock, u.listing_id, u.variant_id
LIMIT ?`, warehouse.StockCurrentViewName, warehouse.ListingSellersTableName, warehouse.StockSpellsViewName, warehouse.StockFactsTableName)

// StockReport reads the units of the seller's published listings from
// stock_current, their time out of stock from stock_spells and the start of the
// present run from stock_facts.
func (r *DuckDBRepository) StockReport(ctx context.Context, sellerID string, now time.Time, limit int) (StockReport, error) {
	rows, err := r.db.QueryContext(ctx, stockReportSQL,
		now.Add(-stockReportWindow).UTC(), now.UTC(), sellerID,
		listingv1.ListingStatus_LISTING_STATUS_PUBLISHED.String(), limit)
	if err != nil {
		return StockReport{}, fmt.Errorf("stock report query: %w", err)
	}
	defer rows.Close()

	var report StockReport
	for rows.Next() {
		var (
			row   StockRow
			since sql.NullTime
			outUS int64
		)
		if err := rows.Scan(&row.ListingID, &row.VariantID, &row.Stock, &since, &outUS, &row.KnownSince,
			&report.Units, &report.OutOfStock); err != nil {
			return StockReport{}, fmt.Errorf("scan stock row: %w", err)
		}
		if since.Valid {
			row.OutOfStockSince = &since.Time
		}
		row.OutOfStock = time.Duration(outUS) * time.Microsecond
		report.Rows = append(report.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return StockReport{}, fmt.Errorf("iterate stock report: %w", err)
	}
	return report, nil
}
