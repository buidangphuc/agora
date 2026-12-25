package index_test

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func TestIT_SortPrice_PagesShowEveryListingOfOnePriceOnceWhileListingsAreUpdated(t *testing.T) {
	for _, sortBy := range []searchv1.SortBy{searchv1.SortBy_SORT_BY_PRICE_ASC, searchv1.SortBy_SORT_BY_PRICE_DESC} {
		t.Run(sortBy.String(), func(t *testing.T) {
			idx, url, name := readyIndex(t)
			refresh := func() {
				if code, body := osDo(t, http.MethodPost, url+"/"+name+"/_refresh", ""); code != http.StatusOK {
					t.Fatalf("refresh: %d %s", code, body)
				}
			}
			const listings, pageSize = 60, 10
			want := make([]string, listings)
			for i := range want {
				want[i] = fmt.Sprintf("l%02d", i)
			}
			for _, i := range rand.New(rand.NewPCG(1, 2)).Perm(listings) {
				upsert(t, idx, liveDoc(want[i], "quokka", 100))
			}
			refresh()

			var got []string
			for from := 0; from < listings; from += pageSize {
				res, err := idx.Search(t.Context(), "quokka", nil, "", 0, 0, 0, sortBy, from, pageSize)
				if err != nil {
					t.Fatalf("page at %d: %v", from, err)
				}
				for _, h := range res.Hits {
					got = append(got, h.ListingID)
				}
				for _, h := range res.Hits[:min(3, len(res.Hits))] {
					upsert(t, idx, liveDoc(h.ListingID, "quokka", 200+int64(from)))
				}
				refresh()
			}
			if !slices.Equal(got, want) {
				t.Errorf("joined pages = %v, want every listing once, equal prices by id", got)
			}
		})
	}
}
