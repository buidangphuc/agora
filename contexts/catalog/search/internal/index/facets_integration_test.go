package index_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index/indextest"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func containerIndex(t *testing.T) (*index.OpenSearchIndex, string, string) {
	t.Helper()
	t.Setenv("OPENSEARCH_TEST_URL", indextest.URL(t))
	return readyIndex(t)
}

func TestIT_PriceFacetCountsFollowTheFilteredSet(t *testing.T) {
	idx, _, _ := containerIndex(t)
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
			{Key: "0-100000", Count: low}, {Key: "100000-500000", Count: mid},
			{Key: "500000-1000000", Count: high}, {Key: "1000000+", Count: top},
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

	narrowed, err := idx.Search(t.Context(), "numbat", nil, "", 100000, 500000, 0, searchv1.SortBy_SORT_BY_PRICE_ASC, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(narrowed); !slices.Equal(got, []string{"l-150", "l-300"}) || narrowed.Total != 2 {
		t.Errorf("narrowed hits = %v of %d, want l-150 and l-300", got, narrowed.Total)
	}
	wantBuckets(t, "narrowed price ranges", narrowed.Facets.PriceRanges, buckets(0, 2, 0, 0)...)
}
