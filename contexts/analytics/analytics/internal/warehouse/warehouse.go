// Package warehouse defines the analytics sink seam: the records the consumer
// produces, the canonical table schemas, and the writer interfaces that the
// DuckDB adapter implements. Adapters depend on warehouse, never the reverse.
package warehouse

import (
	"context"
	"time"
)

// TrackingRecord is the flat, engine-neutral row the consumer maps every
// TrackingEvent (+ its EventEnvelope context) into.
type TrackingRecord struct {
	// EventID is the envelope event_id (uuid); carried so a downstream job can
	// dedupe under at-least-once delivery.
	EventID string
	// EventType is the normalized lowercase EventType name (e.g. "view",
	// "click", "add_to_cart", "impression").
	EventType EventType
	ListingID string
	SessionID string
	// AnonymousID is the cookie/device id (NOT an authenticated user id).
	AnonymousID string
	PagePath    string
	Referrer    string
	// Position is the 1-based rank within a result set (0 when N/A).
	Position    uint32
	SearchQuery string
	// OccurredAt is the envelope occurred_at (producer clock), UTC.
	OccurredAt time.Time
	// PrincipalID / PrincipalType come from the envelope principal (ADR-0003);
	// empty/anonymous when the actor was not authenticated.
	PrincipalID   string
	PrincipalType PrincipalType
	// Properties is the open-ended extension bag, persisted as a JSON column.
	Properties map[string]string
	// PlacementID is the placement slot (e.g. "home_feed", "similar_items").
	PlacementID string
	// ImpressionID is the unique impression uuid linking downstream interactions.
	ImpressionID string
	// ModelVersion is the model generation identifier.
	ModelVersion  string
	Currency      string
	Value         int64
	Price         int64
	Quantity      uint32
	TransactionID string
	Coupon        string
	ItemCategory  string
	ItemListID    string
	ItemListName  string
	EventGroupID  string
	ShippingTier  string
	PaymentType   string
	// GaClientID is the GA4 client id (empty without analytics consent).
	GaClientID string
	// ConsentVersion is the consent policy version (0 = no consent cookie).
	ConsentVersion         int
	ConsentAnalytics       bool
	ConsentMarketing       bool
	ConsentPersonalization bool
}

// Column is one entry of the canonical warehouse schema. The writer builds its
// CREATE TABLE and ALTER TABLE statements from the ordered lists below.
type Column struct {
	Name       string
	DuckDBType string
}

// Schema is the ordered, append-only column list for the `tracking_events`
// table.
var Schema = []Column{
	{"event_id", "VARCHAR"},
	{"event_type", "VARCHAR"},
	{"listing_id", "VARCHAR"},
	{"session_id", "VARCHAR"},
	{"anonymous_id", "VARCHAR"},
	{"page_path", "VARCHAR"},
	{"referrer", "VARCHAR"},
	{"position", "INTEGER"},
	{"search_query", "VARCHAR"},
	{"occurred_at", "TIMESTAMP"},
	{"principal_id", "VARCHAR"},
	{"principal_type", "VARCHAR"},
	{"properties", "JSON"},
	{"placement_id", "VARCHAR"},
	{"impression_id", "VARCHAR"},
	{"model_version", "VARCHAR"},
	{"currency", "VARCHAR"},
	{"value", "BIGINT"},
	{"price", "BIGINT"},
	{"quantity", "INTEGER"},
	{"transaction_id", "VARCHAR"},
	{"coupon", "VARCHAR"},
	{"item_category", "VARCHAR"},
	{"item_list_id", "VARCHAR"},
	{"item_list_name", "VARCHAR"},
	{"event_group_id", "VARCHAR"},
	{"shipping_tier", "VARCHAR"},
	{"payment_type", "VARCHAR"},
	// ingested_at is the sink's own clock at write time (tracking-ingest-integrity
	// D4); occurred_at stays the edge receive time. Null on rows written before
	// the column existed.
	{"ingested_at", "TIMESTAMP"},
	// ga_client_id joins events to ga4_sessions.user_pseudo_id (attributed view).
	{"ga_client_id", "VARCHAR"},
	{"consent_version", "INTEGER"},
	{"consent_analytics", "BOOLEAN"},
	{"consent_marketing", "BOOLEAN"},
	{"consent_personalization", "BOOLEAN"},
}

// AttributedViewName is the resolved events joined to GA4 session attribution.
const AttributedViewName = "tracking_events_attributed"

// Stitching view names (tracking-ingest-integrity D5). The principal_type
// literal for an authenticated visitor is "user" (consumer.principalTypeName).
const (
	IdentityViewName = "tracking_identity"
	ResolvedViewName = "tracking_events_resolved"
)

// CountersTableName is the per-UTC-hour table of what the tracking sink absorbed
// (analytics-data-quality D1): undecodable messages and skipped duplicates.
const CountersTableName = "tracking_ingest_counters"

// IngestCounterWriter is implemented by adapters that keep the ingest counters
// (the DuckDB adapter). The consumer counts a message it cannot decode through it.
// Duplicates are counted by the adapter itself inside Write.
type IngestCounterWriter interface {
	// RecordDecodeFailures adds n to the decode_failures counter of the UTC hour
	// containing at.
	RecordDecodeFailures(ctx context.Context, at time.Time, n int64) error
}

// ColumnNames returns the ordered column names of the canonical schema.
func ColumnNames() []string {
	names := make([]string, len(Schema))
	for i, c := range Schema {
		names[i] = c.Name
	}
	return names
}

// OrderFactRecord is one row in the order_facts warehouse table: an authoritative
// line item emitted by the order service on the PAID transition, or the row that
// corrects it after a cancel or a refund (ADR-0013). OccurredAt is always the time
// of the sale; RecordedAt is the time of the event the row came from.
type OrderFactRecord struct {
	EventID    string
	OrderID    string
	ListingID  string
	VariantID  string
	SellerID   string
	Quantity   int32
	UnitPrice  int64
	Currency   string
	OccurredAt time.Time
	Status     OrderFactStatus
	// BuyerID is the buyer's user id from the event; empty is stored
	// as NULL (unattributed), as are rows ingested before the column existed.
	BuyerID    string
	LineAmount int64
	RecordedAt time.Time
	OrderedAt  time.Time
}

// OrderFactsTableName is the canonical table for authoritative line-item purchase facts.
const OrderFactsTableName = "order_facts"

// OrderFactsNetViewName is the view of the net sales per order, listing and variant;
// every report reads order lines from it.
const OrderFactsNetViewName = "order_facts_net"

// OrderFactsSchema is the canonical schema for order_facts.
var OrderFactsSchema = []Column{
	{"event_id", "VARCHAR"},
	{"order_id", "VARCHAR"},
	{"listing_id", "VARCHAR"},
	{"variant_id", "VARCHAR"},
	{"seller_id", "VARCHAR"},
	{"quantity", "INTEGER"},
	{"unit_price", "BIGINT"},
	{"currency", "VARCHAR"},
	{"occurred_at", "TIMESTAMP"},
	{"status", "VARCHAR"},
	{"buyer_id", "VARCHAR"},
	{"line_amount", "BIGINT"},
	{"recorded_at", "TIMESTAMP"},
	{"ordered_at", "TIMESTAMP"},
}

// OrderFactsColumnNames returns the ordered column names of order_facts.
func OrderFactsColumnNames() []string {
	names := make([]string, len(OrderFactsSchema))
	for i, c := range OrderFactsSchema {
		names[i] = c.Name
	}
	return names
}

// TableName is the single append-only table for tracking.
const TableName = "tracking_events"

// WarehouseWriter is the seam the consumer writes batches through.
type WarehouseWriter interface {
	// Write durably appends a batch of records. It MUST return an error rather
	// than partially/silently dropping rows: the caller commits Kafka offsets
	// only after Write returns nil (at-least-once).
	Write(ctx context.Context, batch []*TrackingRecord) error
	// WriteOrderFacts appends a batch of order line item facts.
	WriteOrderFacts(ctx context.Context, batch []*OrderFactRecord) error
	// Close flushes and releases the underlying handle.
	Close() error
}

// ListingSellerRecord maps a listing to its owning seller. Tracking events carry
// only a listing id, so the seller funnel joins through this table. It is
// derived from the listing service's ListingChanged events (listing.events).
type ListingSellerRecord struct {
	ListingID string
	SellerID  string
	// CategoryID and Price (minor units) are the listing's attributes in the same
	// ListingChanged snapshot; empty / zero are stored as NULL (unknown).
	CategoryID string
	Price      int64
	Status     string
	// UpdatedAt is the envelope occurred_at of the event that produced the row.
	UpdatedAt time.Time
}

// ListingSellersTableName is the listing -> seller mapping table (DuckDB only).
const ListingSellersTableName = "listing_sellers"

// ListingSellerWriter is implemented by adapters that keep the listing -> seller
// mapping (the DuckDB adapter, which also serves the seller queries).
type ListingSellerWriter interface {
	// UpsertListingSellers idempotently inserts or refreshes the mappings in one
	// transaction. Mappings are never deleted: a deleted listing keeps its row so
	// historical tracking events stay attributable to the seller.
	UpsertListingSellers(ctx context.Context, batch []*ListingSellerRecord) error
}

// EngagementFact is the name stored in engagement_facts.fact (engagement-fact-events D3).
type EngagementFact string

// The engagement facts.
const (
	FactFavoriteAdded    EngagementFact = "favorite_added"
	FactFavoriteRemoved  EngagementFact = "favorite_removed"
	FactSellerFollowed   EngagementFact = "seller_followed"
	FactSellerUnfollowed EngagementFact = "seller_unfollowed"
	FactReviewCreated    EngagementFact = "review_created"
	FactReviewHidden     EngagementFact = "review_hidden"
	FactReviewUnhidden   EngagementFact = "review_unhidden"
)

// EngagementFactRecord is one row of engagement_facts: a server-truth preference
// signal published by the engagement service. Fields that do not apply to the fact are
// empty (Rating is 0 and stored as NULL for every fact but review_created).
type EngagementFactRecord struct {
	EventID    string
	Fact       EngagementFact
	UserID     string
	ListingID  string
	SellerID   string
	Rating     int32
	ReviewID   string
	OccurredAt time.Time
}

// Engagement table and view names (DuckDB only).
const (
	EngagementFactsTableName = "engagement_facts"
	FavoritesCurrentViewName = "favorites_current"
	FollowsCurrentViewName   = "follows_current"
)

// EngagementFactWriter is implemented by adapters that keep engagement_facts
// (the DuckDB adapter).
type EngagementFactWriter interface {
	// WriteEngagementFacts appends the batch in one transaction, idempotently on
	// event_id, stamping ingested_at with the sink clock.
	WriteEngagementFacts(ctx context.Context, batch []*EngagementFactRecord) error
}

// GA4 export-import table names.
const (
	GA4SessionsTableName    = "ga4_sessions"
	GA4EventsDailyTableName = "ga4_events_daily"
	GA4ImportRunsTableName  = "ga4_import_runs"
)

// GA4SessionsSchema is the single source for ga4_sessions.
// export_date and ended_at come last so a legacy table gains them by ALTER.
var GA4SessionsSchema = []Column{
	{"user_pseudo_id", "VARCHAR"},
	{"session_id", "VARCHAR"},
	{"source", "VARCHAR"},
	{"medium", "VARCHAR"},
	{"campaign", "VARCHAR"},
	{"landing_page", "VARCHAR"},
	{"ts", "TIMESTAMP"},
	{"export_date", "DATE"},
	{"ended_at", "TIMESTAMP"},
}

// GA4EventsDailySchema is the schema of the ga4_events_daily aggregate.
var GA4EventsDailySchema = []Column{
	{"day", "DATE"},
	{"event_name", "VARCHAR"},
	{"events", "BIGINT"},
}

// GA4ImportRunsSchema is the schema of the ga4_import_runs ledger.
var GA4ImportRunsSchema = []Column{
	{"export_date", "DATE"},
	{"rows", "BIGINT"},
	{"finished_at", "TIMESTAMP"},
}
