// Package index is the search service's read-model store: an OpenSearch index of
// listings, kept up to date by the Kafka indexer and queried by the gRPC search
// API. The engine is behind the Index interface so it can grow to hybrid/vector
// later (ADR-0005) and so handlers/consumers can be tested with a fake.
package index

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/opensearch-project/opensearch-go/v2"
	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

// ListingDoc is the indexed shape of a listing (the read-model document).
// Version is the monotonic read-model version (AD2), sourced from the event's
// occurred_at; the write guard (writeScript) compares it with the stored one so
// out-of-order events cannot overwrite newer state. Rating is not written: no
// listing event carries one (D9); the mapping keeps the field.
type ListingDoc struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Status        string `json:"status"`
	Currency      string `json:"currency"`
	Price         int64  `json:"price"`
	CategoryID    string `json:"category_id"`
	SellerID      string `json:"seller_id"`
	BrandCode     string `json:"brand_code,omitempty"`
	OriginCountry string `json:"origin_country,omitempty"`
	ShopID        string `json:"shop_id,omitempty"`
	Version       int64  `json:"version"`
	// Stock is Listing.stock from the event; nil when the doc holds none. It is
	// written under its own stock_version guard (D2), never with the base fields.
	Stock *int32 `json:"stock,omitempty"`
	// CreatedAt is the CREATED event's occurred_at in epoch millis (D7); nil on
	// every other event. The script keeps the earliest one ever seen.
	CreatedAt     *int64    `json:"created_at,omitempty"`
	Embedding     []float32 `json:"embedding,omitempty"`
	VectorPending bool      `json:"vector_pending,omitempty"`
	// FacetTags are the listing's canonical SPU tags as "group:slug" keywords and
	// SKUs its variants with their own attrs (nested); both come from the tag
	// classifier (attributes.go). TagsPending marks a doc whose classification
	// failed: the write guard then keeps the tags already stored (writeScript).
	FacetTags []string `json:"facet_tags,omitempty"`
	// TagLabels and SKULabels hold the taxonomy names of those tags (AttrLabel).
	TagLabels   []string `json:"tag_labels,omitempty"`
	SKUs        []SkuDoc `json:"skus,omitempty"`
	SKULabels   []string `json:"sku_labels,omitempty"`
	TagsPending bool     `json:"tags_pending,omitempty"`
}

// Hit is one search result.
type Hit struct {
	ListingID string
	Score     float64
	// Stock is the read-model stock from _source (D3); nil when none is projected.
	Stock *int32
	// Text is the rerank document (title + description) from _source; empty when
	// the doc holds neither.
	Text        string
	SoldCount   int64
	RatingAvg   float64
	ReviewCount int64
	SellerID    string
}

// RerankText is the document a cross-encoder scores against the query.
func (d ListingDoc) RerankText() string {
	return strings.TrimSpace(d.Title + "\n" + d.Description)
}

func EmbedText(title, description string) string {
	return strings.TrimSpace(title + " " + description)
}

// FacetBucket is one facet value and the number of matching listings that carry
// it (key = category_id / seller_id / tag slug / price-range id). Label is the
// taxonomy name of a tag. PriceFrom (inclusive) and PriceTo (exclusive) bound a
// price range; 0 means unbounded.
type FacetBucket struct {
	Key       string
	Label     string
	Count     int64
	PriceFrom int64
	PriceTo   int64
}

// Facets are the aggregation counts computed over the SAME filtered set as the
// hits, so the UI can offer filter navigation. Every slice is non-nil (possibly
// empty) so callers never nil-panic on an empty result.
type Facets struct {
	Categories  []FacetBucket
	PriceRanges []FacetBucket
	Ratings     []FacetBucket
	Sellers     []FacetBucket
	Brands      []FacetBucket
	// Tags are the SPU-level canonical tag facets by group and SKUs the variant
	// (nested) facets by group; both non-nil (attributes.go).
	Tags []AttributeFacet
	SKUs []AttributeFacet
}

// SearchResult is a page of hits plus the total match count and facet counts.
type SearchResult struct {
	Hits   []Hit
	Total  int64
	Facets Facets
}

// Index is the read-model port the handler and consumer depend on.
type Index interface {
	EnsureIndex(ctx context.Context) error
	Upsert(ctx context.Context, doc ListingDoc) error
	// UpdateStock applies a ListingStockChanged under the stock_version guard (D2);
	// it never creates a document and is a no-op on a tombstone.
	UpdateStock(ctx context.Context, id string, stock int32, version int64) error
	UpdateSales(ctx context.Context, id string, soldCount int64, version int64) error
	UpdateRating(ctx context.Context, id string, avg float64, reviewCount int64, version int64) error
	// PurgeTombstones removes tombstones applied before olderThan (D6) and
	// returns how many it removed; it never touches a live document.
	PurgeTombstones(ctx context.Context, olderThan time.Time) (int64, error)
	// Delete writes a versioned tombstone (D5); version is the delete event's occurred_at in ns.
	Delete(ctx context.Context, id string, version int64) error
	Search(ctx context.Context, query string, filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32, sortBy searchv1.SortBy, from, size int) (SearchResult, error)
	SearchVector(ctx context.Context, vector []float32, filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32, sortBy searchv1.SortBy, from, size int) (SearchResult, error)
	Suggest(ctx context.Context, prefix string, limit int) ([]string, error)
	// Ping fails when the cluster is unreachable or unhealthy (readiness, boot).
	Ping(ctx context.Context) error
}

// FacetCounter is an optional Index capability: facet aggregations over an
// explicit candidate set (the fused hybrid candidates) under the request filters.
type FacetCounter interface {
	FacetsForIDs(ctx context.Context, ids []string, filters map[string]string) (Facets, error)
}

type RatingFloorCounter interface {
	RatingFloors(ctx context.Context, filters map[string]string, categoryID string, minPrice, maxPrice int64) ([]FacetBucket, error)
}

type ListingStockReader interface {
	ListingStocks(ctx context.Context, ids []string) (map[string]int32, error)
}

// OpenSearchIndex implements Index against an OpenSearch cluster.
type OpenSearchIndex struct {
	client *opensearch.Client
	name   string
	now    func() time.Time
}

// New builds an OpenSearch-backed index for the given URL + index name.
func New(url, name string) (*OpenSearchIndex, error) {
	client, err := opensearch.NewClient(opensearch.Config{Addresses: []string{url}})
	if err != nil {
		return nil, fmt.Errorf("opensearch client: %w", err)
	}
	return &OpenSearchIndex{client: client, name: name, now: time.Now}, nil
}

// Ping checks the cluster answers its root endpoint without an error status.
func (o *OpenSearchIndex) Ping(ctx context.Context) error {
	res, err := opensearchapi.InfoRequest{}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("opensearch ping: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.IsError() {
		return fmt.Errorf("opensearch ping: status %s", res.Status())
	}
	return nil
}

// compile-time assertion.
var _ Index = (*OpenSearchIndex)(nil)
