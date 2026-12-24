package index_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func bulkIndex(t *testing.T, url, name string, docs []index.ListingDoc) {
	t.Helper()
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	for _, d := range docs {
		if err := enc.Encode(map[string]any{"index": map[string]any{"_id": d.ID}}); err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(d); err != nil {
			t.Fatal(err)
		}
	}
	code, out := osDo(t, http.MethodPost, url+"/"+name+"/_bulk?refresh=true", body.String())
	if code != http.StatusOK || !strings.Contains(out, `"errors":false`) {
		t.Fatalf("bulk index: %d %.300s", code, out)
	}
}

func TestIT_NewestPagingWalks5000ListingsOnce(t *testing.T) {
	const total, pageSize, perInstant = 5000, 50, 3
	idx, url, name := containerIndex(t)
	docs := make([]index.ListingDoc, total)
	for i := range docs {
		docs[i] = createdDoc(fmt.Sprintf("l-%04d", (i*1237)%total), "sitemap", 100, 1700000000000+int64(i/perInstant))
	}
	bulkIndex(t, url, name, docs)
	slices.SortFunc(docs, func(a, b index.ListingDoc) int {
		return cmp.Or(cmp.Compare(*b.CreatedAt, *a.CreatedAt), strings.Compare(a.ID, b.ID))
	})

	for from := 0; from < total; from += pageSize {
		res, err := idx.Search(t.Context(), "", nil, "", 0, 0, 0, searchv1.SortBy_SORT_BY_NEWEST, from, pageSize)
		if err != nil {
			t.Fatalf("page at %d: %v", from, err)
		}
		if res.Total != total {
			t.Fatalf("total at %d = %d, want %d", from, res.Total, total)
		}
		want := make([]string, 0, pageSize)
		for _, d := range docs[from : from+pageSize] {
			want = append(want, d.ID)
		}
		if got := hitIDs(res); !slices.Equal(got, want) {
			t.Fatalf("page at %d = %v, want %v", from, got, want)
		}
	}
}
