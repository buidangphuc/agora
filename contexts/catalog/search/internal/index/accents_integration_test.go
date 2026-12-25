package index_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func lexicalIDs(t *testing.T, idx *index.OpenSearchIndex, query string) []string {
	t.Helper()
	res, err := idx.Search(t.Context(), query, nil, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
	if err != nil {
		t.Fatalf("Search %q: %v", query, err)
	}
	return hitIDs(res)
}

func suggestions(t *testing.T, idx *index.OpenSearchIndex, prefix string) []string {
	t.Helper()
	out, err := idx.Suggest(t.Context(), prefix, 10)
	if err != nil {
		t.Fatalf("Suggest %q: %v", prefix, err)
	}
	return out
}

func TestIT_Search_MatchesWithoutAccents(t *testing.T) {
	idx, _, _ := readyIndex(t)
	upsert(t, idx, liveDoc("phone", "Điện thoại Samsung", 100))
	upsert(t, idx, liveDoc("shirt", "Áo đỏ", 100))
	lamp := liveDoc("lamp", "Lamp", 100)
	lamp.Description = "Ánh sáng dịu nhẹ"
	upsert(t, idx, lamp)

	for query, want := range map[string]string{
		"dien thoai":  "phone",
		"điện thoại":  "phone",
		"DIEN THOAI":  "phone",
		"do":          "shirt",
		"ao do":       "shirt",
		"anh sang":    "lamp",
		"sáng diu":    "lamp",
		"thoại dien":  "phone",
		"samsung":     "phone",
		"dien thoại ": "phone",
	} {
		if got := lexicalIDs(t, idx, query); !slices.Equal(got, []string{want}) {
			t.Errorf("Search %q = %v, want [%s]", query, got, want)
		}
	}

	if err := idx.UpdateStock(t.Context(), "phone", 7, 200); err != nil {
		t.Fatalf("UpdateStock: %v", err)
	}
	if got := lexicalIDs(t, idx, "dien thoai"); !slices.Equal(got, []string{"phone"}) {
		t.Errorf("after a stock update, Search = %v, want [phone]", got)
	}
}

func TestIT_Search_ExactAccentsRankFirst(t *testing.T) {
	idx, _, _ := readyIndex(t)
	upsert(t, idx, liveDoc("sale", "Bán gỗ", 100))
	upsert(t, idx, liveDoc("table", "Bàn gỗ", 100))
	upsert(t, idx, liveDoc("sale2", "Bán bán bán", 100))
	upsert(t, idx, liveDoc("phone", "Điện thoại", 100))
	upsert(t, idx, liveDoc("electronics", "Điện tử", 100))

	for query, want := range map[string]string{"bàn": "table", "bàn gỗ": "table", "bán gỗ": "sale", "điện thoai": "phone"} {
		got := lexicalIDs(t, idx, query)
		if len(got) < 2 || got[0] != want {
			t.Errorf("Search %q = %v, want %s first and the other tones behind it", query, got, want)
		}
	}
}

func TestIT_Suggest_MatchesWithoutAccents(t *testing.T) {
	idx, _, _ := readyIndex(t)
	upsert(t, idx, liveDoc("sale", "Bán gỗ", 100))
	upsert(t, idx, liveDoc("table", "Bàn gỗ", 100))
	upsert(t, idx, liveDoc("phone", "Điện thoại Samsung", 100))
	draft := liveDoc("draft", "Điện thoại nháp", 100)
	draft.Status = "draft"
	upsert(t, idx, draft)

	for _, prefix := range []string{"dien th", "điện th", "dien thoai sam", "die"} {
		if got := suggestions(t, idx, prefix); !slices.Equal(got, []string{"Điện thoại Samsung"}) {
			t.Errorf("Suggest %q = %v, want only the published phone", prefix, got)
		}
	}
	if got := suggestions(t, idx, "bàn"); !slices.Equal(got, []string{"Bàn gỗ", "Bán gỗ"}) {
		t.Errorf("Suggest bàn = %v, want the exact title first", got)
	}
}

func TestIT_Search_IndexWithoutFoldedFieldsKeepsWorking(t *testing.T) {
	idx, url, name := itIndex(t)
	if code, body := osDo(t, http.MethodPut, url+"/"+name, `{"mappings":{"properties":{
		"id":{"type":"keyword"},"status":{"type":"keyword"},"category_id":{"type":"keyword"},"seller_id":{"type":"keyword"},
		"price":{"type":"long"},"version":{"type":"long"},
		"title":{"type":"search_as_you_type"},"description":{"type":"text"}}}}`); code != http.StatusOK {
		t.Fatalf("create old index: %d %s", code, body)
	}
	if err := idx.EnsureIndex(t.Context()); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}
	upsert(t, idx, liveDoc("phone", "Điện thoại", 100))

	if got := lexicalIDs(t, idx, "điện thoại"); !slices.Equal(got, []string{"phone"}) {
		t.Errorf("Search = %v, want [phone]", got)
	}
	if got := suggestions(t, idx, "điện th"); !slices.Equal(got, []string{"Điện thoại"}) {
		t.Errorf("Suggest = %v, want [Điện thoại]", got)
	}
}
