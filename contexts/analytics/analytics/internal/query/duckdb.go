package query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

// DuckDBRepository answers the seller queries with real aggregations over the
// DuckDB `tracking_events` table. It is read-only: every statement is a SELECT.
// It reuses the writer's *sql.DB (see duckdb.Writer.DB) so it shares the single
// in-process handle rather than opening a second, lock-conflicting connection.
type DuckDBRepository struct {
	db *sql.DB
}

// NewDuckDBRepository wraps an already-open handle to the warehouse database.
func NewDuckDBRepository(db *sql.DB) *DuckDBRepository {
	return &DuckDBRepository{db: db}
}

// SellerFunnel aggregates impressions, views, adds from tracking_events and
// distinct orders from order_facts_net (ADR-0013). Tracking events carry no seller
// id, so they are attributed through listing_sellers (listing_id -> seller_id);
// events on a listing with no known seller are excluded from every seller funnel.
func (r *DuckDBRepository) SellerFunnel(ctx context.Context, sellerID string, from, to time.Time) (Funnel, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	trackingQ := fmt.Sprintf(`
SELECT
  COUNT(*) FILTER (WHERE t.event_type = '%[3]s') AS impressions,
  COUNT(*) FILTER (WHERE t.event_type = '%[4]s')       AS views,
  COUNT(*) FILTER (WHERE t.event_type = '%[5]s') AS adds,
  (COUNT(DISTINCT t.transaction_id) FILTER (WHERE t.event_type = '%[6]s' AND t.transaction_id <> '')
   + COUNT(*) FILTER (WHERE t.event_type = '%[6]s' AND COALESCE(t.transaction_id, '') = '')) AS begin_checkouts,
  (COUNT(DISTINCT t.transaction_id) FILTER (WHERE t.event_type = '%[7]s' AND t.transaction_id <> '')
   + COUNT(*) FILTER (WHERE t.event_type = '%[7]s' AND COALESCE(t.transaction_id, '') = '')) AS purchases
FROM %[1]s t
JOIN %[2]s ls ON ls.listing_id = t.listing_id
WHERE ls.seller_id = ?
  AND t.occurred_at >= ? AND t.occurred_at <= ?`,
		warehouse.TableName, warehouse.ListingSellersTableName,
		warehouse.EventImpression, warehouse.EventView, warehouse.EventAddToCart,
		warehouse.EventBeginCheckout, warehouse.EventPurchase)

	var f Funnel
	row := r.db.QueryRowContext(ctx, trackingQ, sellerID, from.UTC(), to.UTC())
	if err := row.Scan(&f.Impressions, &f.Views, &f.Adds, &f.BeginCheckouts, &f.Purchases); err != nil {
		return Funnel{}, fmt.Errorf("seller funnel tracking query: %w", err)
	}

	//nolint:gosec // only fixed identifiers are interpolated
	ordersQ := fmt.Sprintf(`
SELECT
  COUNT(DISTINCT order_id) AS orders
FROM %s
WHERE seller_id = ?
  AND occurred_at >= ? AND occurred_at <= ?`,
		warehouse.OrderFactsNetViewName)

	orderRow := r.db.QueryRowContext(ctx, ordersQ, sellerID, from.UTC(), to.UTC())
	if err := orderRow.Scan(&f.Orders); err != nil {
		return Funnel{}, fmt.Errorf("seller funnel orders query: %w", err)
	}

	return f, nil
}

// RevenueBreakdown returns per-day revenue/order-count and the top-N SKUs by
// revenue for sellerID over [from, to] from the net sales in order_facts_net.
func (r *DuckDBRepository) RevenueBreakdown(ctx context.Context, sellerID string, from, to time.Time, topN int) (Breakdown, error) {
	if topN <= 0 {
		topN = defaultTopSKULimit
	}
	var b Breakdown

	//nolint:gosec // only fixed identifiers are interpolated
	dayQ := fmt.Sprintf(`
SELECT
  strftime(%s, '%%Y-%%m-%%d')   AS day,
  COALESCE(SUM(line_amount), 0) AS revenue,
  COUNT(DISTINCT order_id)      AS order_count
FROM %s
WHERE seller_id = ?
  AND occurred_at >= ? AND occurred_at <= ?
GROUP BY 1
ORDER BY 1`,
		vietnamTime("occurred_at"), warehouse.OrderFactsNetViewName)

	dayRows, err := r.db.QueryContext(ctx, dayQ, sellerID, from.UTC(), to.UTC())
	if err != nil {
		return Breakdown{}, fmt.Errorf("revenue-by-day query: %w", err)
	}
	defer dayRows.Close()
	for dayRows.Next() {
		var d DayRevenue
		if err := dayRows.Scan(&d.Day, &d.Revenue, &d.OrderCount); err != nil {
			return Breakdown{}, fmt.Errorf("scan day revenue: %w", err)
		}
		b.Days = append(b.Days, d)
	}
	if err := dayRows.Err(); err != nil {
		return Breakdown{}, fmt.Errorf("iterate day revenue: %w", err)
	}

	//nolint:gosec // only fixed identifiers are interpolated
	skuQ := fmt.Sprintf(`
SELECT
  COALESCE(NULLIF(variant_id, ''), listing_id) AS sku,
  listing_id                                   AS listing_id,
  COALESCE(SUM(line_amount), 0)                AS revenue,
  COALESCE(SUM(quantity), 0)                   AS units_sold
FROM %s
WHERE seller_id = ?
  AND occurred_at >= ? AND occurred_at <= ?
GROUP BY 1, 2
ORDER BY revenue DESC, sku ASC
LIMIT ?`,
		warehouse.OrderFactsNetViewName)

	skuRows, err := r.db.QueryContext(ctx, skuQ, sellerID, from.UTC(), to.UTC(), topN)
	if err != nil {
		return Breakdown{}, fmt.Errorf("top-sku query: %w", err)
	}
	defer skuRows.Close()
	for skuRows.Next() {
		var s TopSku
		if err := skuRows.Scan(&s.SKU, &s.ListingID, &s.Revenue, &s.UnitsSold); err != nil {
			return Breakdown{}, fmt.Errorf("scan top sku: %w", err)
		}
		b.TopSkus = append(b.TopSkus, s)
	}
	if err := skuRows.Err(); err != nil {
		return Breakdown{}, fmt.Errorf("iterate top sku: %w", err)
	}
	return b, nil
}

// PlatformOrderSummary counts distinct paid orders and sums GMV over order_facts_net
// for occurred_at >= since, across all sellers.
func (r *DuckDBRepository) PlatformOrderSummary(ctx context.Context, since time.Time) (OrderSummary, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
SELECT
  COUNT(DISTINCT order_id)      AS orders,
  COALESCE(SUM(line_amount), 0) AS gmv
FROM %s
WHERE occurred_at >= ?`, warehouse.OrderFactsNetViewName)

	var s OrderSummary
	if err := r.db.QueryRowContext(ctx, q, since.UTC()).Scan(&s.OrderCount, &s.GMV); err != nil {
		return OrderSummary{}, fmt.Errorf("platform order summary query: %w", err)
	}
	return s, nil
}

// RecentOrders returns the latest paid orders, one row per order.
func (r *DuckDBRepository) RecentOrders(ctx context.Context, limit int) ([]RecentOrder, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
SELECT
  order_id,
  MIN(seller_id)    AS seller_id,
  SUM(line_amount)  AS total,
  MAX(occurred_at)  AS paid_at
FROM %s
GROUP BY order_id
ORDER BY paid_at DESC, order_id ASC
LIMIT ?`, warehouse.OrderFactsNetViewName)

	rows, err := r.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("recent orders query: %w", err)
	}
	defer rows.Close()
	var out []RecentOrder
	for rows.Next() {
		var o RecentOrder
		if err := rows.Scan(&o.OrderID, &o.SellerID, &o.Total, &o.PaidAt); err != nil {
			return nil, fmt.Errorf("scan recent order: %w", err)
		}
		o.PaidAt = o.PaidAt.UTC()
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent orders: %w", err)
	}
	return out, nil
}

// compile-time assertion that the adapter satisfies the seam.
var _ Repository = (*DuckDBRepository)(nil)

// listingScopedTypes are the event types that must carry a listing_id.
var listingScopedTypes = map[warehouse.EventType]bool{
	warehouse.EventView: true, warehouse.EventClick: true, warehouse.EventAddToCart: true, warehouse.EventImpression: true,
}

// TrackingQuality measures the tracking stream over [since, until] on occurred_at
// from tracking_events_resolved, plus the ingest counters of the overlapping hours.
func (r *DuckDBRepository) TrackingQuality(ctx context.Context, since, until time.Time) (TrackingQualityData, error) {
	var out TrackingQualityData
	since, until = since.UTC(), until.UTC()

	//nolint:gosec // only fixed identifiers are interpolated
	typeQ := fmt.Sprintf(`
SELECT event_type,
  COUNT(*)                          AS events,
  COUNT(DISTINCT user_key)          AS visitors,
  AVG(CASE WHEN COALESCE(listing_id, '') = '' THEN 1.0 ELSE 0.0 END) AS missing_ratio
FROM %s
WHERE occurred_at >= ? AND occurred_at <= ?
GROUP BY event_type
ORDER BY event_type`, warehouse.ResolvedViewName)
	rows, err := r.db.QueryContext(ctx, typeQ, since, until)
	if err != nil {
		return out, fmt.Errorf("tracking quality per-type query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t TypeQuality
		if err := rows.Scan(&t.EventType, &t.Events, &t.Visitors, &t.MissingListingRatio); err != nil {
			return out, fmt.Errorf("scan tracking type quality: %w", err)
		}
		t.ListingScoped = listingScopedTypes[t.EventType]
		if !t.ListingScoped {
			t.MissingListingRatio = 0
		}
		out.Types = append(out.Types, t)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate tracking type quality: %w", err)
	}

	// Rows without ingested_at (written before tracking-ingest-integrity) are
	// excluded from the lag statistics and the freshness.
	//nolint:gosec // only fixed identifiers are interpolated
	lagQ := fmt.Sprintf(`
SELECT
  quantile_cont(epoch(ingested_at) - epoch(occurred_at), 0.5),
  quantile_cont(epoch(ingested_at) - epoch(occurred_at), 0.95),
  max(ingested_at)
FROM %s
WHERE occurred_at >= ? AND occurred_at <= ? AND ingested_at IS NOT NULL`, warehouse.TableName)
	var p50, p95 sql.NullFloat64
	var last sql.NullTime
	if err := r.db.QueryRowContext(ctx, lagQ, since, until).Scan(&p50, &p95, &last); err != nil {
		return out, fmt.Errorf("tracking quality lag query: %w", err)
	}
	if p50.Valid && p95.Valid {
		out.HasLag, out.LagP50Seconds, out.LagP95Seconds = true, p50.Float64, p95.Float64
	}
	if last.Valid {
		out.LastIngestedAt = last.Time.UTC()
	}

	//nolint:gosec // only fixed identifiers are interpolated
	counterQ := fmt.Sprintf(`
SELECT COALESCE(SUM(decode_failures), 0), COALESCE(SUM(duplicates_skipped), 0)
FROM %s
WHERE hour >= ? AND hour <= ?`, warehouse.CountersTableName)
	if err := r.db.QueryRowContext(ctx, counterQ, since.Truncate(time.Hour), until).
		Scan(&out.DecodeFailures, &out.Duplicates); err != nil {
		return out, fmt.Errorf("tracking quality counters query: %w", err)
	}
	return out, nil
}

var _ QualityRepository = (*DuckDBRepository)(nil)

var fallbackTiers = map[string]bool{"popular": true, "serving-fallback": true}

func ServedByFallback(modelVersion string) bool {
	parts := strings.Split(modelVersion, "/")
	return len(parts) == 4 && fallbackTiers[parts[1]]
}

// RecommendationPerformance attributes clicks, add-to-carts and purchases to the
// (placement, model_version) of the impression that was served, over
// tracking_events_resolved (recs-attribution-hardening). Purchases are net
// order lines (order_facts_net), not beacons. A conversion is credited once, to the earliest
// click by the same user_key on the same listing that precedes it by at most
// attributionHours. MatureClicks counts clicks whose attribution window had
// closed at until; MaturePurchases the purchases credited to them.
func (r *DuckDBRepository) RecommendationPerformance(ctx context.Context, since, until time.Time, attributionHours int) ([]PerformanceRow, error) {
	return r.placementPerformance(ctx, "", since, until, attributionHours)
}

const SearchResultsPlacement = "search_results"

func (r *DuckDBRepository) SearchPerformance(ctx context.Context, since, until time.Time, attributionHours int) ([]PerformanceRow, error) {
	return r.placementPerformance(ctx, SearchResultsPlacement, since, until, attributionHours)
}

func (r *DuckDBRepository) placementPerformance(ctx context.Context, placement string, since, until time.Time, attributionHours int) ([]PerformanceRow, error) {
	since, until = since.UTC(), until.UTC()
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
WITH ie AS (
  SELECT event_id, impression_id, placement_id, COALESCE(model_version, '') AS model_version,
         listing_id, occurred_at
  FROM %[1]s
  WHERE event_type = '%[3]s' AND occurred_at >= ? AND occurred_at <= ?
    AND COALESCE(impression_id, '') <> '' AND COALESCE(placement_id, '') <> ''
    AND (? = '' OR placement_id = ?)
),
-- An impression is the triple (impression_id, placement_id, model_version): a reused id
-- under another placement or model is another impression, not collapsed by min().
imp AS (
  SELECT impression_id, placement_id, model_version, count(*) AS item_impressions
  FROM ie GROUP BY impression_id, placement_id, model_version
),
-- A click counts only on a listing the impression showed, at or before the click, and is
-- credited to exactly one impression: the latest qualifying impression event. A click that
-- carries a placement or model must match it; an empty one matches any.
clk AS (
  SELECT e.event_id, e.user_key, e.listing_id, e.occurred_at, ie.placement_id, ie.model_version,
         (e.occurred_at + to_hours(CAST(? AS BIGINT)) <= ?) AS mature
  FROM %[1]s e JOIN ie
    ON e.impression_id = ie.impression_id AND e.listing_id = ie.listing_id
   AND ie.occurred_at <= e.occurred_at
  WHERE e.event_type = '%[4]s' AND e.occurred_at >= ? AND e.occurred_at <= ?
    AND (COALESCE(e.placement_id, '') = '' OR e.placement_id = ie.placement_id)
    AND (COALESCE(e.model_version, '') = '' OR e.model_version = ie.model_version)
  QUALIFY row_number() OVER (PARTITION BY e.event_id
          ORDER BY ie.occurred_at DESC, ie.placement_id, ie.model_version, ie.event_id) = 1
),
-- Add-to-carts stay client beacons (no server-side cart fact in the warehouse).
atc AS (
  SELECT k.placement_id, k.model_version
  FROM %[1]s c JOIN clk k
    ON c.user_key = k.user_key AND c.listing_id = k.listing_id
   AND c.occurred_at BETWEEN k.occurred_at AND k.occurred_at + to_hours(CAST(? AS BIGINT))
  WHERE c.event_type = '%[5]s' AND c.occurred_at <= ?
    AND COALESCE(c.listing_id, '') <> ''
    -- An event with no user and no anonymous id resolves to the shared key 'anon:';
    -- joining on it would credit one visitor's cart to another visitor's click.
    AND c.user_key <> '%[6]s'
  QUALIFY row_number() OVER (PARTITION BY c.event_id ORDER BY k.occurred_at, k.event_id) = 1
),
-- Purchases are server truth: net order lines whose buyer is the click's user. A purchase
-- beacon is ignored (forgeable); a line with no buyer is never attributed.
pur AS (
  SELECT k.placement_id, k.model_version, k.mature
  FROM %[2]s o JOIN clk k
    ON o.buyer_id = k.user_key AND o.listing_id = k.listing_id
   AND o.occurred_at BETWEEN k.occurred_at AND k.occurred_at + to_hours(CAST(? AS BIGINT))
  WHERE COALESCE(o.buyer_id, '') <> '' AND o.occurred_at <= ?
  QUALIFY row_number() OVER (PARTITION BY o.order_id, o.listing_id, o.variant_id ORDER BY k.occurred_at, k.event_id) = 1
),
i AS (
  SELECT placement_id, model_version, count(*) AS impressions, sum(item_impressions) AS item_impressions
  FROM imp GROUP BY placement_id, model_version
),
k AS (
  SELECT placement_id, model_version, count(*) AS clicks,
         count(*) FILTER (WHERE mature) AS mature_clicks
  FROM clk GROUP BY placement_id, model_version
),
v AS (
  SELECT placement_id, model_version, count(*) AS add_to_carts FROM atc GROUP BY placement_id, model_version
),
p AS (
  SELECT placement_id, model_version, count(*) AS purchases,
         count(*) FILTER (WHERE mature) AS mature_purchases
  FROM pur GROUP BY placement_id, model_version
)
SELECT i.placement_id, i.model_version, i.impressions, i.item_impressions,
       COALESCE(k.clicks, 0), COALESCE(v.add_to_carts, 0), COALESCE(p.purchases, 0),
       COALESCE(k.mature_clicks, 0), COALESCE(p.mature_purchases, 0)
FROM i
LEFT JOIN k USING (placement_id, model_version)
LEFT JOIN v USING (placement_id, model_version)
LEFT JOIN p USING (placement_id, model_version)
ORDER BY i.placement_id, i.model_version`, warehouse.ResolvedViewName, warehouse.OrderFactsNetViewName,
		warehouse.EventImpression, warehouse.EventClick, warehouse.EventAddToCart, warehouse.AnonUserKeyPrefix)
	rows, err := r.db.QueryContext(ctx, q,
		since, until, placement, placement,
		attributionHours, until, since, until, // clk: mature flag, window
		attributionHours, until, // atc
		attributionHours, until) // pur
	if err != nil {
		return nil, fmt.Errorf("recommendation performance query: %w", err)
	}
	defer rows.Close()
	var out []PerformanceRow
	for rows.Next() {
		var p PerformanceRow
		if err := rows.Scan(&p.PlacementID, &p.ModelVersion, &p.Impressions, &p.ItemImpressions,
			&p.Clicks, &p.AddToCarts, &p.Purchases, &p.MatureClicks, &p.MaturePurchases); err != nil {
			return nil, fmt.Errorf("scan recommendation performance: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recommendation performance: %w", err)
	}
	return out, nil
}

var _ PerformanceRepository = (*DuckDBRepository)(nil)

// ChannelFunnel counts the funnel event types per (source, medium, campaign)
// over [from, to] from tracking_events_attributed; purchases are distinct
// transaction ids. A non-empty sellerID restricts to that seller's listings.
func (r *DuckDBRepository) ChannelFunnel(ctx context.Context, sellerID string, from, to time.Time) ([]ChannelFunnelRow, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
SELECT t.source, t.medium, t.campaign,
  COUNT(*) FILTER (WHERE t.event_type = '%[3]s')  AS impressions,
  COUNT(*) FILTER (WHERE t.event_type = '%[4]s')        AS views,
  COUNT(*) FILTER (WHERE t.event_type = '%[5]s') AS adds,
  COUNT(*) FILTER (WHERE t.event_type = '%[6]s') AS begin_checkouts,
  COUNT(DISTINCT t.transaction_id) FILTER (WHERE t.event_type = '%[7]s') AS purchases
FROM %[1]s t
WHERE t.event_type IN ('%[4]s','%[3]s','%[5]s','%[6]s','%[7]s')
  AND t.occurred_at >= ? AND t.occurred_at <= ?
  AND (? = '' OR t.listing_id IN (SELECT listing_id FROM %[2]s WHERE seller_id = ?))
GROUP BY t.source, t.medium, t.campaign
ORDER BY t.source, t.medium, t.campaign`,
		warehouse.AttributedViewName, warehouse.ListingSellersTableName,
		warehouse.EventImpression, warehouse.EventView, warehouse.EventAddToCart,
		warehouse.EventBeginCheckout, warehouse.EventPurchase)
	rows, err := r.db.QueryContext(ctx, q, from.UTC(), to.UTC(), sellerID, sellerID)
	if err != nil {
		return nil, fmt.Errorf("channel funnel query: %w", err)
	}
	defer rows.Close()
	var out []ChannelFunnelRow
	for rows.Next() {
		var c ChannelFunnelRow
		if err := rows.Scan(&c.Source, &c.Medium, &c.Campaign, &c.Impressions, &c.Views, &c.Adds, &c.BeginCheckouts, &c.Purchases); err != nil {
			return nil, fmt.Errorf("channel funnel scan: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
