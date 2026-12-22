package duckdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/buidangphuc/team-analytics/internal/warehouse"
)

// createTableDDL builds `CREATE TABLE IF NOT EXISTS tracking_events (...)` from
// the canonical schema using each column's DuckDB type.
func createTableDDL() string {
	cols := make([]string, len(warehouse.Schema))
	for i, c := range warehouse.Schema {
		cols[i] = fmt.Sprintf("%s %s", c.Name, c.DuckDBType)
	}
	return fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s (\n  %s\n)",
		warehouse.TableName, strings.Join(cols, ",\n  "),
	)
}

func createOrderFactsTableDDL() string {
	cols := make([]string, len(warehouse.OrderFactsSchema))
	for i, c := range warehouse.OrderFactsSchema {
		cols[i] = fmt.Sprintf("%s %s", c.Name, c.DuckDBType)
	}
	return fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s (\n  %s\n)",
		warehouse.OrderFactsTableName, strings.Join(cols, ",\n  "),
	)
}

func (w *Writer) ensureSchema(ctx context.Context) error {
	if _, err := w.db.ExecContext(ctx, createTableDDL()); err != nil {
		return fmt.Errorf("ensure %s table: %w", warehouse.TableName, err)
	}

	// Idempotent column migrations for existing databases (Gap G6)
	for _, c := range warehouse.Schema {
		alterSQL := fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", warehouse.TableName, c.Name, c.DuckDBType)
		if _, err := w.db.ExecContext(ctx, alterSQL); err != nil {
			return fmt.Errorf("migrate column %s: %w", c.Name, err)
		}
	}

	if _, err := w.db.ExecContext(ctx, createOrderFactsTableDDL()); err != nil {
		return fmt.Errorf("ensure %s table: %w", warehouse.OrderFactsTableName, err)
	}

	for _, c := range warehouse.OrderFactsSchema {
		alterSQL := fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", warehouse.OrderFactsTableName, c.Name, c.DuckDBType)
		if _, err := w.db.ExecContext(ctx, alterSQL); err != nil {
			return fmt.Errorf("migrate order_facts column %s: %w", c.Name, err)
		}
	}

	for _, t := range []struct {
		name   string
		schema []warehouse.Column
	}{
		{warehouse.GA4SessionsTableName, warehouse.GA4SessionsSchema},
		{warehouse.GA4EventsDailyTableName, warehouse.GA4EventsDailySchema},
		{warehouse.GA4ImportRunsTableName, warehouse.GA4ImportRunsSchema},
	} {
		cols := make([]string, len(t.schema))
		for i, c := range t.schema {
			cols[i] = c.Name + " " + c.DuckDBType
		}
		if _, err := w.db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s)", t.name, strings.Join(cols, ", "))); err != nil {
			return fmt.Errorf("ensure %s table: %w", t.name, err)
		}
		for _, c := range t.schema {
			if _, err := w.db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", t.name, c.Name, c.DuckDBType)); err != nil {
				return fmt.Errorf("migrate %s column %s: %w", t.name, c.Name, err)
			}
		}
	}

	if _, err := w.db.ExecContext(ctx, erasedUsersDDL); err != nil {
		return fmt.Errorf("ensure %s table: %w", warehouse.ErasedUsersTableName, err)
	}

	listingSellersDDL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  listing_id VARCHAR PRIMARY KEY,
  seller_id  VARCHAR NOT NULL,
  updated_at TIMESTAMP NOT NULL
)`, warehouse.ListingSellersTableName)
	if _, err := w.db.ExecContext(ctx, listingSellersDDL); err != nil {
		return fmt.Errorf("ensure %s table: %w", warehouse.ListingSellersTableName, err)
	}
	// Idempotent column migration (featurestore-item-attributes): rows stored before these
	// columns existed keep NULL until the listing's events are replayed.
	for _, col := range []struct{ name, typ string }{{"category_id", "VARCHAR"}, {"price", "BIGINT"}, {"status", "VARCHAR"}} {
		alterSQL := fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", warehouse.ListingSellersTableName, col.name, col.typ)
		if _, err := w.db.ExecContext(ctx, alterSQL); err != nil {
			return fmt.Errorf("migrate %s column %s: %w", warehouse.ListingSellersTableName, col.name, err)
		}
	}

	if _, err := w.db.ExecContext(ctx, countersDDL); err != nil {
		return fmt.Errorf("ensure %s table: %w", warehouse.CountersTableName, err)
	}

	for _, ddl := range []string{engagementFactsDDL, engagementFactsReviewIDDDL, favoritesCurrentDDL, followsCurrentDDL} {
		if _, err := w.db.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("ensure engagement facts schema: %w", err)
		}
	}

	// Create or replace standard ga4_events view
	//nolint:gosec // only fixed identifiers are interpolated
	createViewSQL := fmt.Sprintf(`CREATE OR REPLACE VIEW ga4_events AS
SELECT
  event_id,
  CASE event_type
    WHEN 'view' THEN 'view_item'
    WHEN 'click' THEN 'select_item'
    WHEN 'impression' THEN 'view_item_list'
    ELSE event_type
  END AS event_name,
  listing_id AS item_id,
  session_id,
  anonymous_id,
  page_path,
  referrer AS page_referrer,
  position AS index,
  search_query AS search_term,
  occurred_at,
  principal_id,
  principal_type,
  properties,
  placement_id,
  impression_id,
  model_version,
  currency,
  value,
  price,
  quantity,
  transaction_id,
  coupon,
  item_category,
  item_list_id,
  item_list_name,
  event_group_id,
  shipping_tier,
  payment_type
FROM %s`, warehouse.TableName)

	if _, err := w.db.ExecContext(ctx, createViewSQL); err != nil {
		return fmt.Errorf("ensure ga4_events view: %w", err)
	}

	// Stitching views (tracking-ingest-integrity D5). Created after the column
	// migrations so t.* includes ingested_at.
	for _, ddl := range []string{identityViewDDL, resolvedViewDDL} {
		if _, err := w.db.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("ensure stitching view: %w", err)
		}
	}

	if _, err := w.db.ExecContext(ctx, attributedViewDDL); err != nil {
		return fmt.Errorf("ensure attributed view: %w", err)
	}

	return nil
}

// attributedViewDDL adds source, medium, campaign, landing_page: the GA4 session
// of the event's client whose window [ts, min(next session ts, ended_at+30min))
// holds the event; '(none)' when there is no client id or no such session.
var attributedViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %[1]s AS
WITH win AS (
  SELECT user_pseudo_id, source, medium, campaign, landing_page, ts,
    LEAST(COALESCE(LEAD(ts) OVER (PARTITION BY user_pseudo_id ORDER BY ts), ended_at + INTERVAL 30 MINUTE),
          ended_at + INTERVAL 30 MINUTE) AS win_end
  FROM %[2]s WHERE user_pseudo_id IS NOT NULL AND user_pseudo_id <> ''
)
SELECT r.*,
  COALESCE(w.source, '(none)') AS source,
  COALESCE(w.medium, '(none)') AS medium,
  COALESCE(w.campaign, '(none)') AS campaign,
  COALESCE(w.landing_page, '(none)') AS landing_page
FROM %[3]s r LEFT JOIN win w
  ON r.ga_client_id = w.user_pseudo_id AND r.occurred_at >= w.ts AND r.occurred_at < w.win_end`,
	warehouse.AttributedViewName, warehouse.GA4SessionsTableName, warehouse.ResolvedViewName)

var engagementFactsDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  event_id    VARCHAR,
  fact        VARCHAR,
  user_id     VARCHAR,
  listing_id  VARCHAR,
  seller_id   VARCHAR,
  rating      INTEGER,
  occurred_at TIMESTAMP,
  ingested_at TIMESTAMP,
  review_id   VARCHAR
)`, warehouse.EngagementFactsTableName)

// engagementFactsReviewIDDDL adds review_id to databases created before it existed;
// legacy rows keep NULL (no backfill).
var engagementFactsReviewIDDDL = fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS review_id VARCHAR`,
	warehouse.EngagementFactsTableName)

// currentStateViewDDL keeps the (user, key) pairs whose latest fact among
// (onFact, offFact) is onFact. Ties on occurred_at resolve by event_id order.
func currentStateViewDDL(view, key, onFact, offFact string) string {
	return fmt.Sprintf(`CREATE OR REPLACE VIEW %[1]s AS
SELECT user_id, %[2]s, occurred_at
FROM (
  SELECT user_id, %[2]s, fact, occurred_at,
    row_number() OVER (PARTITION BY user_id, %[2]s ORDER BY occurred_at DESC, event_id DESC) AS rn
  FROM %[5]s
  WHERE fact IN ('%[3]s', '%[4]s')
) WHERE rn = 1 AND fact = '%[3]s'`, view, key, onFact, offFact, warehouse.EngagementFactsTableName)
}

var favoritesCurrentDDL = currentStateViewDDL(warehouse.FavoritesCurrentViewName, "listing_id",
	warehouse.FactFavoriteAdded, warehouse.FactFavoriteRemoved)

var followsCurrentDDL = currentStateViewDDL(warehouse.FollowsCurrentViewName, "seller_id",
	warehouse.FactSellerFollowed, warehouse.FactSellerUnfollowed)

// countersDDL is the per-UTC-hour ingest counter table (analytics-data-quality D1).
var countersDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  hour TIMESTAMP PRIMARY KEY,
  decode_failures BIGINT NOT NULL DEFAULT 0,
  duplicates_skipped BIGINT NOT NULL DEFAULT 0
)`, warehouse.CountersTableName)

// identityViewDDL maps each anonymous id seen on USER-principal events to that
// principal. The anonymous id comes from the beacon body (unauthenticated), so an
// id seen with more than one account is ambiguous and is not stitched: a logged-in
// user cannot claim another visitor's anonymous history by replaying its id.
var identityViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS
SELECT anonymous_id, any_value(principal_id) AS principal_id
FROM %s
WHERE principal_type = 'user' AND anonymous_id <> ''
GROUP BY anonymous_id
HAVING count(DISTINCT principal_id) = 1`, warehouse.IdentityViewName, warehouse.TableName)

// resolvedViewDDL adds user_key: the event's own USER principal, else the
// stitched principal, else "anon:<anonymous_id>".
var resolvedViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS
SELECT t.*, CASE
  WHEN t.principal_type = 'user' THEN t.principal_id
  WHEN i.principal_id IS NOT NULL THEN i.principal_id
  ELSE 'anon:' || t.anonymous_id END AS user_key
FROM %s t LEFT JOIN %s i USING (anonymous_id)`,
	warehouse.ResolvedViewName, warehouse.TableName, warehouse.IdentityViewName)
