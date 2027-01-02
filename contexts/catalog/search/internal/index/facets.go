package index

import (
	"context"
	"fmt"
	"strconv"
)

// osAggregations mirrors the aggregation block OpenSearch returns for the four
// facets. terms aggs yield a buckets ARRAY; the keyed range/filters aggs yield a
// buckets OBJECT (key -> {doc_count}), so those are decoded as maps.
type osAggregations struct {
	Categories  osTermsAgg  `json:"categories"`
	Sellers     osTermsAgg  `json:"sellers"`
	Brands      osTermsAgg  `json:"brands"`
	PriceRanges osKeyedAgg  `json:"price_ranges"`
	TagFacets   osTermsAgg  `json:"tag_facets"`
	SkuFacets   osSkuAgg    `json:"sku_facets"`
	TagLabels   osTermsAgg  `json:"tag_labels"`
	SkuLabels   osTermsAgg  `json:"sku_labels"`
	Floor4      *osCountAgg `json:"rating_floor_4"`
	Floor3      *osCountAgg `json:"rating_floor_3"`
	FloorScope  *struct {
		Scope struct {
			Floor4 *osCountAgg `json:"rating_floor_4"`
			Floor3 *osCountAgg `json:"rating_floor_3"`
		} `json:"scope"`
	} `json:"rating_floor_scope"`
}

type osCountAgg struct {
	DocCount int64 `json:"doc_count"`
}

type osTermsAgg struct {
	Buckets []struct {
		Key      any   `json:"key"`
		DocCount int64 `json:"doc_count"`
	} `json:"buckets"`
}

type osKeyedAgg struct {
	Buckets map[string]struct {
		DocCount int64 `json:"doc_count"`
	} `json:"buckets"`
}

// priceRangeBucket is a fixed price facet bucket. from/to are the OpenSearch
// range bounds (0 == unbounded on that side); label is the emitted FacetBucket
// key, an opaque id for callers, and drives a stable output order.
type priceRangeBucket struct {
	label string
	from  int64
	to    int64
}

// priceRangeBuckets are the fixed price-range facet buckets (F2): 0-100k,
// 100k-500k, 500k-1M, 1M+. Order here is the emitted facet order.
var priceRangeBuckets = []priceRangeBucket{
	{label: "0-100000", from: 0, to: 100000},
	{label: "100000-500000", from: 100000, to: 500000},
	{label: "500000-1000000", from: 500000, to: 1000000},
	{label: "1000000+", from: 1000000, to: 0},
}

// facetAggs builds the aggregation block requested alongside every SearchListings
// query. It aggregates over the post-filter matched set (aggs sit outside the
// query in the request body but count only documents the query matched).
func facetAggs(filters map[string]string) map[string]any {
	return facetAggsScoped(filters, nil)
}

func ratingFloorAggs() map[string]any {
	return map[string]any{
		"rating_floor_4": map[string]any{"filter": ratingClause(4)},
		"rating_floor_3": map[string]any{"filter": ratingClause(3)},
	}
}

func facetAggsScoped(filters map[string]string, ratingScope map[string]any) map[string]any {
	priceRanges := make([]map[string]any, 0, len(priceRangeBuckets))
	for _, b := range priceRangeBuckets {
		r := map[string]any{"key": b.label}
		if b.from > 0 {
			r["from"] = b.from
		}
		if b.to > 0 {
			r["to"] = b.to
		}
		priceRanges = append(priceRanges, r)
	}
	aggs := map[string]any{
		"categories": map[string]any{"terms": map[string]any{"field": "category_id", "size": 50}},
		"sellers":    map[string]any{"terms": map[string]any{"field": "seller_id", "size": 50}},
		"brands":     map[string]any{"terms": map[string]any{"field": "brand_code", "size": 100}},
		"price_ranges": map[string]any{"range": map[string]any{
			"field":  "price",
			"keyed":  true,
			"ranges": priceRanges,
		}},
	}
	for k, v := range attrAggs(filters) {
		aggs[k] = v
	}
	if ratingScope != nil {
		aggs["rating_floor_scope"] = map[string]any{
			"global": map[string]any{},
			"aggs":   map[string]any{"scope": map[string]any{"filter": ratingScope, "aggs": ratingFloorAggs()}},
		}
	} else {
		for k, v := range ratingFloorAggs() {
			aggs[k] = v
		}
	}
	return aggs
}

// parseFacets turns the raw aggregation block into Facets. Every slice is
// initialized (never nil), so an empty result set yields empty — not nil —
// facet buckets. Terms buckets are emitted in the order OpenSearch returns them
// (by count desc); the keyed price buckets are emitted in the fixed order
// defined above so the UI order is stable regardless of JSON map iteration.
func parseFacets(aggs osAggregations) Facets {
	f := Facets{
		Categories:  make([]FacetBucket, 0, len(aggs.Categories.Buckets)),
		Sellers:     make([]FacetBucket, 0, len(aggs.Sellers.Buckets)),
		PriceRanges: make([]FacetBucket, 0, len(priceRangeBuckets)),
		Brands:      make([]FacetBucket, 0, len(aggs.Brands.Buckets)),
		Ratings:     []FacetBucket{},
		Tags:        parseTagFacets(aggs.TagFacets, parseLabels(aggs.TagLabels)),
		SKUs:        parseSkuFacets(aggs.SkuFacets, parseLabels(aggs.SkuLabels)),
	}
	for _, b := range aggs.Categories.Buckets {
		f.Categories = append(f.Categories, FacetBucket{Key: termKey(b.Key), Count: b.DocCount})
	}
	for _, b := range aggs.Sellers.Buckets {
		f.Sellers = append(f.Sellers, FacetBucket{Key: termKey(b.Key), Count: b.DocCount})
	}
	for _, b := range aggs.Brands.Buckets {
		f.Brands = append(f.Brands, FacetBucket{Key: termKey(b.Key), Count: b.DocCount})
	}
	f4, f3 := aggs.Floor4, aggs.Floor3
	if aggs.FloorScope != nil {
		f4, f3 = aggs.FloorScope.Scope.Floor4, aggs.FloorScope.Scope.Floor3
	}
	if f4 != nil && f3 != nil {
		f.Ratings = append(f.Ratings, FacetBucket{Key: "4", Count: f4.DocCount}, FacetBucket{Key: "3", Count: f3.DocCount})
	}
	for _, b := range priceRangeBuckets {
		f.PriceRanges = append(f.PriceRanges, FacetBucket{Key: b.label, Count: aggs.PriceRanges.Buckets[b.label].DocCount, PriceFrom: b.from, PriceTo: b.to})
	}
	return f
}

// termKey renders a terms-aggregation key (a keyword is a string; a numeric
// field comes back as a JSON number) as the string facet key.
func termKey(k any) string {
	switch v := k.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", v)
	}
}

// FacetsForIDs aggregates the facets over exactly the listings in ids that also
// satisfy the structured filters (same aggregations as Search), so a fused
// hybrid candidate set reports facets for the set the hits come from.
func (o *OpenSearchIndex) FacetsForIDs(ctx context.Context, ids []string, filters map[string]string) (Facets, error) {
	if len(ids) == 0 {
		return parseFacets(osAggregations{}), nil
	}
	body := map[string]any{
		"size": 0,
		"query": map[string]any{
			"bool": map[string]any{
				"filter": append(buildFilterClauses(filters, "", 0, 0, 0), map[string]any{"terms": map[string]any{"id": ids}}),
			},
		},
		"aggs": facetAggs(filters),
	}
	var parsed osSearchResponse
	if err := o.doSearch(ctx, body, &parsed); err != nil {
		return Facets{}, err
	}
	return parseFacets(parsed.Aggregations), nil
}

func (o *OpenSearchIndex) RatingFloors(ctx context.Context, filters map[string]string, categoryID string, minPrice, maxPrice int64) ([]FacetBucket, error) {
	body := map[string]any{
		"size": 0,
		"query": map[string]any{
			"bool": map[string]any{"filter": buildFilterClauses(filters, categoryID, minPrice, maxPrice, 0)},
		},
		"aggs": ratingFloorAggs(),
	}
	var parsed osSearchResponse
	if err := o.doSearch(ctx, body, &parsed); err != nil {
		return nil, err
	}
	return parseFacets(parsed.Aggregations).Ratings, nil
}
