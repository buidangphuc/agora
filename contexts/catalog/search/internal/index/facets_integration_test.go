package index_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func TestIT_PriceFacetCountsFollowTheFilteredSet(t *testing.T) {
	idx, _, _ := readyIndex(t)
	for id, price := range map[string]int64{"l-50": 50000, "l-150": 150000, "l-300": 300000, "l-700": 700000} {
		d := liveDoc(id, "numbat", 100)
		d.Price = price
		upsert(t, idx, d)
	}
	draft := liveDoc("l-draft", "numbat", 100)
	draft.Price, draft.Status = 60000, "draft"
	upsert(t, idx, draft)

	buckets := func(low, mid, high, top int64) []index.FacetBucket {
		return []index.FacetBucket{
			{Key: "0-100000", Count: low, PriceTo: 100000},
			{Key: "100000-500000", Count: mid, PriceFrom: 100000, PriceTo: 500000},
			{Key: "500000-1000000", Count: high, PriceFrom: 500000, PriceTo: 1000000},
			{Key: "1000000+", Count: top, PriceFrom: 1000000},
		}
	}
	all, err := idx.Search(t.Context(), "numbat", nil, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 4 {
		t.Errorf("total = %d, want 4", all.Total)
	}
	wantBuckets(t, "all price ranges", all.Facets.PriceRanges, buckets(1, 2, 1, 0)...)

	edge := liveDoc("l-100", "numbat", 100)
	edge.Price = 100000
	upsert(t, idx, edge)
	first := all.Facets.PriceRanges[0]
	cheap, err := idx.Search(t.Context(), "numbat", nil, "", first.PriceFrom, first.PriceTo-1, 0, searchv1.SortBy_SORT_BY_PRICE_ASC, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(cheap); !slices.Equal(got, []string{"l-50"}) || cheap.Total != first.Count {
		t.Errorf("hits of the first bucket = %v of %d, want l-50 and the count %d of the bucket", got, cheap.Total, first.Count)
	}

	narrowed, err := idx.Search(t.Context(), "numbat", nil, "", 100000, 500000, 0, searchv1.SortBy_SORT_BY_PRICE_ASC, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(narrowed); !slices.Equal(got, []string{"l-100", "l-150", "l-300"}) || narrowed.Total != 3 {
		t.Errorf("narrowed hits = %v of %d, want l-100, l-150 and l-300", got, narrowed.Total)
	}
	wantBuckets(t, "narrowed price ranges", narrowed.Facets.PriceRanges, buckets(0, 3, 0, 0)...)
}

func TestIT_BrandAndOriginFilterAndBrandCounts(t *testing.T) {
	idx, _, _ := readyIndex(t)
	for id, attrs := range map[string][2]string{"l-1": {"SAMSUNG", "VN"}, "l-2": {"SAMSUNG", "KR"}, "l-3": {"SONY", "VN"}, "l-4": {"", ""}} {
		d := liveDoc(id, "numbat", 100)
		d.BrandCode, d.OriginCountry = attrs[0], attrs[1]
		upsert(t, idx, d)
	}
	search := func(filters map[string]string) index.SearchResult {
		res, err := idx.Search(t.Context(), "numbat", filters, "", 0, 0, 0, searchv1.SortBy_SORT_BY_PRICE_ASC, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	wantBuckets(t, "brands", search(nil).Facets.Brands, index.FacetBucket{Key: "SAMSUNG", Count: 2}, index.FacetBucket{Key: "SONY", Count: 1})
	got := hitIDs(search(map[string]string{"brand_code": "SAMSUNG", "origin_country": "VN"}))
	if !slices.Equal(got, []string{"l-1"}) {
		t.Errorf("filtered = %v, want l-1", got)
	}
}
