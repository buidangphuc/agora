package index_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

func shopDoc(id, shopID string, cos float64) index.ListingDoc {
	d := liveDoc(id, "quokka lamp", 100)
	d.ShopID = shopID
	d.SellerID = "seller-of-" + shopID
	d.Embedding = unitAt(cos)
	return d
}

func sortedHitIDs(res index.SearchResult) []string {
	out := make([]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, h.ListingID)
	}
	slices.Sort(out)
	return out
}

func TestSearchFiltersByShop(t *testing.T) {
	idx, _, _ := readyIndex(t)
	upsert(t, idx, shopDoc("a1", "shop-a", 0.2))
	upsert(t, idx, shopDoc("a2", "shop-a", 0.1))
	upsert(t, idx, shopDoc("b1", "shop-b", 1.0))
	draft := shopDoc("a-draft", "shop-a", 0.9)
	draft.Status = "draft"
	upsert(t, idx, draft)
	filter := map[string]string{"shop_id": "shop-a"}

	lexical, err := idx.Search(context.Background(), "quokka", filter, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	vector, err := idx.SearchVector(context.Background(), make384(), filter, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	for leg, res := range map[string]index.SearchResult{"lexical": lexical, "vector": vector} {
		if got := sortedHitIDs(res); !slices.Equal(got, []string{"a1", "a2"}) {
			t.Errorf("%s: %v, want [a1 a2]", leg, got)
		}
	}
}

func TestIT_ExistingIndexGainsShopID(t *testing.T) {
	idx, url, name := itIndex(t)
	code, body := osDo(t, http.MethodPut, url+"/"+name, `{"settings":{"index":{"knn":true}},"mappings":{"properties":{"id":{"type":"keyword"},"embedding":{"type":"knn_vector","dimension":384,"method":{"name":"hnsw","engine":"faiss","space_type":"cosinesimil"}}}}}}`)
	if code != 200 {
		t.Fatalf("create old index: %d %s", code, body)
	}
	if err := idx.EnsureIndex(context.Background()); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}
	if got := mappedType(t, url, name, "shop_id"); got != "keyword" {
		t.Fatalf("shop_id mapped as %q, want keyword", got)
	}
}
