package warehouse

import (
	"context"
	"time"
)

// Stock table and view names (DuckDB only).
const (
	StockFactsTableName  = "stock_facts"
	StockCurrentViewName = "stock_current"
	StockSpellsViewName  = "stock_spells"
)

// StockFactsSchema is the canonical schema for stock_facts.
var StockFactsSchema = []Column{
	{"event_id", "VARCHAR"},
	{"listing_id", "VARCHAR"},
	{"variant_id", "VARCHAR"},
	{"stock", "INTEGER"},
	{"full_listing", "BOOLEAN"},
	{"occurred_at", "TIMESTAMP"},
	{"ingested_at", "TIMESTAMP"},
}

// StockFactRecord is the stock of one sellable unit after one event.
type StockFactRecord struct {
	EventID     string
	ListingID   string
	VariantID   string
	Stock       int32
	FullListing bool
	OccurredAt  time.Time
}

// StockFactWriter is implemented by adapters that keep stock_facts.
type StockFactWriter interface {
	// WriteStockFacts appends the batch in one transaction, idempotently on event_id.
	WriteStockFacts(ctx context.Context, batch []*StockFactRecord) error
}

// ListingEventWriter stores what the listing consumer reads from listing.events.
type ListingEventWriter interface {
	ListingSellerWriter
	StockFactWriter
}
