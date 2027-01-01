package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const (
	stockReportWindow = 720 * time.Hour
	minDaysWithStock  = 7 * 24 * time.Hour
)

//nolint:gosec // only fixed identifiers are interpolated
var stockUnitsSQL = fmt.Sprintf(`
WITH span AS (
  SELECT CAST(? AS TIMESTAMP) AS window_start, CAST(? AS TIMESTAMP) AS window_end
), unit AS (
  SELECT c.listing_id, c.variant_id, c.stock
  FROM %[1]s c
  JOIN %[2]s ls ON ls.listing_id = c.listing_id
  WHERE ls.seller_id = ? AND ls.status = ?
), spell AS (
  SELECT h.listing_id, h.variant_id, h.stock, h.started_at, h.ended_at,
    lead(h.started_at) OVER (PARTITION BY h.listing_id, h.variant_id ORDER BY h.started_at, h.ended_at NULLS LAST) AS next_started_at
  FROM %[3]s h
  JOIN unit u ON u.listing_id = h.listing_id AND u.variant_id = h.variant_id
), age AS (
  SELECT h.listing_id, h.variant_id,
    min(h.started_at) AS known_since,
    max(h.ended_at) FILTER (WHERE h.next_started_at IS NULL OR h.next_started_at > h.ended_at) AS absent_until,
    CAST(COALESCE(sum(greatest(0,
      epoch_us(least(COALESCE(h.ended_at, span.window_end), span.window_end))
      - epoch_us(greatest(h.started_at, span.window_start))
    )) FILTER (WHERE h.stock = 0), 0) AS BIGINT) AS out_us,
    CAST(COALESCE(sum(greatest(0,
      epoch_us(least(COALESCE(h.ended_at, span.window_end), span.window_end))
      - epoch_us(greatest(h.started_at, span.window_start))
    )) FILTER (WHERE h.stock > 0), 0) AS BIGINT) AS stocked_us
  FROM spell h
  CROSS JOIN span
  GROUP BY h.listing_id, h.variant_id
), fact AS (
  SELECT f.listing_id, f.variant_id, f.stock, f.occurred_at,
    {'at': f.occurred_at, 'id': f.event_id} AS position,
    max({'at': f.occurred_at, 'id': f.event_id}) FILTER (WHERE f.stock > 0) OVER (PARTITION BY f.listing_id, f.variant_id) AS stocked_position
  FROM %[4]s f
  JOIN unit u ON u.listing_id = f.listing_id AND u.variant_id = f.variant_id
), run AS (
  SELECT f.listing_id, f.variant_id, min(f.occurred_at) AS zero_since
  FROM fact f
  JOIN age a ON a.listing_id = f.listing_id AND a.variant_id = f.variant_id
  WHERE f.stock = 0 AND (f.stocked_position IS NULL OR f.position > f.stocked_position)
    AND (a.absent_until IS NULL OR f.occurred_at > a.absent_until)
  GROUP BY f.listing_id, f.variant_id
), sale AS (
  SELECT s.listing_id, COALESCE(s.variant_id, '') AS variant_id,
    CAST(sum(s.quantity) AS BIGINT) AS units,
    CAST(sum(s.line_amount) AS BIGINT) AS revenue,
    CAST(sum(s.quantity) FILTER (WHERE s.occurred_at >= a.known_since) AS BIGINT) AS paced_units
  FROM %[5]s s
  JOIN age a ON a.listing_id = s.listing_id AND a.variant_id = COALESCE(s.variant_id, '')
  CROSS JOIN span
  WHERE s.seller_id = ? AND s.occurred_at >= span.window_start AND s.occurred_at <= span.window_end
  GROUP BY 1, 2
), sold AS (
  SELECT u.listing_id, u.variant_id, u.stock,
    r.zero_since AS out_since,
    a.out_us, a.known_since,
    COALESCE(s.units, 0) AS units_30d,
    COALESCE(s.revenue, 0) AS revenue_30d,
    COALESCE(s.paced_units, 0) AS paced_units,
    a.stocked_us,
    u.stock > 0 AND a.known_since <= span.window_start AND COALESCE(s.units, 0) = 0 AS unsold_30d
  FROM unit u
  JOIN age a ON a.listing_id = u.listing_id AND a.variant_id = u.variant_id
  LEFT JOIN run r ON r.listing_id = u.listing_id AND r.variant_id = u.variant_id
  LEFT JOIN sale s ON s.listing_id = u.listing_id AND s.variant_id = u.variant_id
  CROSS JOIN span
), ranked AS (
  SELECT *,
    COALESCE(sum(greatest(revenue_30d, 0)) OVER (
      ORDER BY revenue_30d DESC, listing_id, variant_id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING
    ), 0) AS revenue_before,
    sum(greatest(revenue_30d, 0)) OVER () AS revenue_total,
    count(*) OVER () AS units,
    count(*) FILTER (WHERE stock = 0) OVER () AS units_out,
    count(*) FILTER (WHERE unsold_30d) OVER () AS units_unsold
  FROM sold
)
SELECT listing_id, variant_id, stock, out_since, out_us, known_since, units_30d, revenue_30d,
  CASE WHEN stock > 0 AND paced_units > 0 AND stocked_us >= %[6]d
    THEN CAST(stock AS DOUBLE) * stocked_us / %[7]d / paced_units END AS days_of_cover,
  CASE
    WHEN revenue_30d <= 0 THEN ''
    WHEN revenue_before * 100 < revenue_total * 80 THEN 'A'
    WHEN revenue_before * 100 < revenue_total * 95 THEN 'B'
    ELSE 'C'
  END AS abc_class,
  unsold_30d, units, units_out, units_unsold
FROM ranked
`, warehouse.StockCurrentViewName, warehouse.ListingSellersTableName, warehouse.StockSpellsViewName,
	warehouse.StockFactsTableName, warehouse.OrderFactsNetViewName,
	minDaysWithStock.Microseconds(), (24 * time.Hour).Microseconds())

var stockReportSQL = map[StockView]string{
	StockViewUrgent: stockUnitsSQL + "ORDER BY stock <> 0, out_since, stock, listing_id, variant_id\nLIMIT ?",
	StockViewUnsold: stockUnitsSQL + "ORDER BY NOT unsold_30d, stock DESC, listing_id, variant_id\nLIMIT ?",
}

// StockReport reads the units of the seller's published listings from
// stock_current, their time out of stock from stock_spells, the start of the
// present run from stock_facts and their sales from order_facts_net.
func (r *DuckDBRepository) StockReport(ctx context.Context, sellerID string, now time.Time, view StockView, limit int) (StockReport, error) {
	rows, err := r.db.QueryContext(ctx, stockReportSQL[view],
		now.Add(-stockReportWindow).UTC(), now.UTC(), sellerID,
		listingv1.ListingStatus_LISTING_STATUS_PUBLISHED.String(), sellerID, limit)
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
			cover sql.NullFloat64
		)
		if err := rows.Scan(&row.ListingID, &row.VariantID, &row.Stock, &since, &outUS, &row.KnownSince,
			&row.Units30d, &row.Revenue30d, &cover, &row.AbcClass, &row.Unsold30d,
			&report.Units, &report.OutOfStock, &report.Unsold); err != nil {
			return StockReport{}, fmt.Errorf("scan stock row: %w", err)
		}
		if since.Valid {
			row.OutOfStockSince = &since.Time
		}
		row.OutOfStock = time.Duration(outUS) * time.Microsecond
		if cover.Valid {
			row.DaysOfCover = &cover.Float64
		}
		if view == StockViewUnsold && !row.Unsold30d {
			continue
		}
		report.Rows = append(report.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return StockReport{}, fmt.Errorf("iterate stock report: %w", err)
	}
	return report, nil
}
