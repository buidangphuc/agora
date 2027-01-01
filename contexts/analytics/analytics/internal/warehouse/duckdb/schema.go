package duckdb

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

// createTableDDL builds `CREATE TABLE IF NOT EXISTS <table> (...)` from a
// canonical schema using each column's DuckDB type.
func createTableDDL(table string, schema []warehouse.Column) string {
	cols := make([]string, len(schema))
	for i, c := range schema {
		cols[i] = c.Name + " " + c.DuckDBType
	}
	return fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n  %s\n)", table, strings.Join(cols, ",\n  "))
}

type schemaStep struct {
	name string
	ddl  string
}

func (w *Writer) ensureSchema(ctx context.Context) error {
	for _, s := range schemaSteps() {
		if _, err := w.db.ExecContext(ctx, s.ddl); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	return nil
}

// schemaSteps lists the schema statements in the order they must run: the views
// come last because they read columns that the migrations add.
func schemaSteps() []schemaStep {
	return slices.Concat(
		ensureTable(warehouse.TableName, createTableDDL(warehouse.TableName, warehouse.Schema)),
		addColumns(warehouse.TableName, "migrate column", warehouse.Schema),
		schemaTable(warehouse.OrderFactsTableName, warehouse.OrderFactsSchema),
		schemaTable(warehouse.GA4SessionsTableName, warehouse.GA4SessionsSchema),
		schemaTable(warehouse.GA4EventsDailyTableName, warehouse.GA4EventsDailySchema),
		schemaTable(warehouse.GA4ImportRunsTableName, warehouse.GA4ImportRunsSchema),
		ensureTable(warehouse.ErasedUsersTableName, erasedUsersDDL),
		ensureTable(warehouse.ListingSellersTableName, listingSellersDDL),
		migrateTable(warehouse.ListingSellersTableName, listingSellersAddedColumns),
		schemaTable(warehouse.StockFactsTableName, warehouse.StockFactsSchema),
		ensureTable(warehouse.CountersTableName, countersDDL),
		[]schemaStep{
			{"ensure engagement facts schema", engagementFactsDDL},
			{"ensure engagement facts schema", engagementFactsReviewIDDDL},
			{"ensure engagement facts schema", favoritesCurrentDDL},
			{"ensure engagement facts schema", followsCurrentDDL},
			{"ensure order_facts_net view", orderFactsNetViewDDL},
			{"ensure stock_current view", stockCurrentViewDDL},
			{"ensure stock_spells view", stockSpellsViewDDL},
			{"ensure ga4_events view", ga4EventsViewDDL},
			{"ensure stitching view", identityViewDDL},
			{"ensure stitching view", resolvedViewDDL},
			{"ensure attributed view", attributedViewDDL},
		},
	)
}

func schemaTable(table string, schema []warehouse.Column) []schemaStep {
	return append(ensureTable(table, createTableDDL(table, schema)), migrateTable(table, schema)...)
}

func ensureTable(table, ddl string) []schemaStep {
	return []schemaStep{{"ensure " + table + " table", ddl}}
}

func migrateTable(table string, columns []warehouse.Column) []schemaStep {
	return addColumns(table, "migrate "+table+" column", columns)
}

func addColumns(table, label string, columns []warehouse.Column) []schemaStep {
	steps := make([]schemaStep, len(columns))
	for i, c := range columns {
		steps[i] = schemaStep{
			name: label + " " + c.Name,
			ddl:  fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", table, c.Name, c.DuckDBType),
		}
	}
	return steps
}

var listingSellersDDL = fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
  listing_id VARCHAR PRIMARY KEY,
  seller_id  VARCHAR NOT NULL,
  updated_at TIMESTAMP NOT NULL
)`, warehouse.ListingSellersTableName)

// listingSellersAddedColumns came later (featurestore-item-attributes): rows stored before
// these columns existed keep NULL until the listing's events are replayed.
var listingSellersAddedColumns = []warehouse.Column{
	{Name: "category_id", DuckDBType: "VARCHAR"},
	{Name: "price", DuckDBType: "BIGINT"},
	{Name: "status", DuckDBType: "VARCHAR"},
}

var orderFactsNetViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS
SELECT
  order_id,
  listing_id,
  variant_id,
  max(seller_id)                    AS seller_id,
  max(buyer_id)                     AS buyer_id,
  min(occurred_at)                  AS occurred_at,
  CAST(sum(quantity) AS BIGINT)     AS quantity,
  CAST(sum(line_amount) AS BIGINT)  AS line_amount,
  COALESCE(min(ordered_at), min(occurred_at)) AS ordered_at
FROM %s
GROUP BY order_id, listing_id, variant_id
HAVING sum(quantity) > 0 OR sum(line_amount) > 0`, warehouse.OrderFactsNetViewName, warehouse.OrderFactsTableName)

func ga4EventCases() string {
	var cases strings.Builder
	for _, eventType := range slices.Sorted(maps.Keys(warehouse.GA4EventNames)) {
		fmt.Fprintf(&cases, " WHEN '%s' THEN '%s'", eventType, warehouse.GA4EventNames[eventType])
	}
	return cases.String()
}

//nolint:gosec // only fixed identifiers are interpolated
var ga4EventsViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW ga4_events AS
SELECT
  event_id,
  CASE event_type%s ELSE event_type END AS event_name,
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
FROM %s`, ga4EventCases(), warehouse.TableName)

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
func currentStateViewDDL(view, key string, onFact, offFact warehouse.EngagementFact) string {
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
WHERE principal_type = '%s' AND anonymous_id <> ''
GROUP BY anonymous_id
HAVING count(DISTINCT principal_id) = 1`, warehouse.IdentityViewName, warehouse.TableName, warehouse.PrincipalUser)

// resolvedViewDDL adds user_key: the event's own USER principal, else the
// stitched principal, else "anon:<anonymous_id>".
var resolvedViewDDL = fmt.Sprintf(`CREATE OR REPLACE VIEW %[1]s AS
SELECT t.*, CASE
  WHEN t.principal_type = '%[4]s' THEN t.principal_id
  WHEN i.principal_id IS NOT NULL THEN i.principal_id
  ELSE '%[5]s' || t.anonymous_id END AS user_key
FROM %[2]s t LEFT JOIN %[3]s i USING (anonymous_id)`,
	warehouse.ResolvedViewName, warehouse.TableName, warehouse.IdentityViewName,
	warehouse.PrincipalUser, warehouse.AnonUserKeyPrefix)
