package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/store"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

type priceIndex struct {
	mockIndex
	minPrice, maxPrice int64
}

func (p *priceIndex) Search(ctx context.Context, q string, f map[string]string, c string, minPrice, maxPrice int64, r int32, s searchv1.SortBy, from, size int) (index.SearchResult, error) {
	p.minPrice, p.maxPrice = minPrice, maxPrice
	return p.mockIndex.Search(ctx, q, f, c, minPrice, maxPrice, r, s, from, size)
}

func TestSearchRefusesAnUnknownFilterKey(t *testing.T) {
	ctx := userCtx("buyer_1", "search:read", "search:write")
	for _, key := range []string{"category", "min_price", "max_price", "min_rating", "Status", "tags.color", ""} {
		mi := &mockIndex{}
		_, err := newHandler(t, mi, newFakeSaved()).SearchListings(ctx, &searchv1.SearchListingsRequest{Query: "x", Filters: map[string]string{key: "1"}})
		if status.Code(err) != codes.InvalidArgument || mi.searchCalls != 0 {
			t.Errorf("filter %q: err = %v after %d queries, want InvalidArgument and none", key, err, mi.searchCalls)
		}
	}
}

func TestSearchAcceptsEveryKnownFilterKey(t *testing.T) {
	filters := map[string]string{
		"category_id": "c", "seller_id": "s", "currency": "VND", "status": "published",
		"in_stock": "true", "tag.color": "den", "sku.size": "xl",
	}
	mi := &mockIndex{}
	if _, err := newHandler(t, mi, newFakeSaved()).SearchListings(userCtx("buyer_1", "search:read"), &searchv1.SearchListingsRequest{Query: "x", Filters: filters}); err != nil {
		t.Fatal(err)
	}
	if len(mi.lastFilters) != len(filters) {
		t.Errorf("filters at the index = %v, want %v", mi.lastFilters, filters)
	}
}

func TestSaveSearchRefusesAFilterItCannotRun(t *testing.T) {
	ctx := userCtx("buyer_1", "search:read", "search:write")
	for _, filters := range []string{
		`{"category":"cat-home"}`, `{"min_price":"abc"}`, `{"min_price":"-1"}`, `{"max_price":"1.5"}`,
		`{"min_rating":"7"}`, `{"max_price":"99999999999999999999"}`,
	} {
		_, err := newHandler(t, &mockIndex{}, newFakeSaved()).SaveSearch(ctx, &searchv1.SaveSearchRequest{Query: "x", FiltersJson: filters})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: err = %v, want InvalidArgument", filters, err)
		}
	}
}

func TestRunSavedSearchAppliesTheStoredPriceRange(t *testing.T) {
	ctx := userCtx("buyer_1", "search:read", "search:write")
	pi := &priceIndex{}
	h := newHandler(t, pi, newFakeSaved())
	saved, err := h.SaveSearch(ctx, &searchv1.SaveSearchRequest{FiltersJson: `{"min_price":"100000","max_price":"499999","min_rating":"4","seller_id":"s"}`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunSavedSearch(ctx, &searchv1.RunSavedSearchRequest{Id: saved.GetSavedSearch().GetId()}); err != nil {
		t.Fatal(err)
	}
	if pi.minPrice != 100000 || pi.maxPrice != 499999 || pi.lastMinRating != 4 {
		t.Errorf("index got prices %d..%d and min_rating %d", pi.minPrice, pi.maxPrice, pi.lastMinRating)
	}
	if len(pi.lastFilters) != 1 || pi.lastFilters["seller_id"] != "s" {
		t.Errorf("filters at the index = %v, want the seller only", pi.lastFilters)
	}
}

func TestRunSavedSearchRefusesAStoredUnknownKey(t *testing.T) {
	repo := newFakeSaved()
	row, err := repo.Create(t.Context(), store.SavedSearch{UserID: "buyer_1", Query: "x", FiltersJSON: `{"city":"hanoi"}`})
	if err != nil {
		t.Fatal(err)
	}
	mi := &mockIndex{}
	_, err = newHandler(t, mi, repo).RunSavedSearch(userCtx("buyer_1", "search:read"), &searchv1.RunSavedSearchRequest{Id: row.ID})
	if status.Code(err) != codes.InvalidArgument || mi.searchCalls != 0 {
		t.Errorf("err = %v after %d queries, want InvalidArgument and none", err, mi.searchCalls)
	}
}
