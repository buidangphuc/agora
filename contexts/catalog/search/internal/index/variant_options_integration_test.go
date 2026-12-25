package index_test

import (
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

func TestIT_Options_OutageKeepsOtherGroupsOnly(t *testing.T) {
	idx, url, name := readyIndex(t)
	upsert(t, idx, phone("a", 10, nil,
		sku("a1", 3, "capacity:512gb", "color:den", "size:l"),
		sku("a2", 3, "capacity:256gb", "color:trang")))
	pending := phone("a", 20, nil, sku("a1", 3, "color:do"), sku("a3", 3, "color:xam"))
	pending.TagsPending = true
	upsert(t, idx, pending)

	attrs := map[string][]any{}
	skus, _ := mustSource(t, url, name, "a")["skus"].([]any)
	for _, raw := range skus {
		s := raw.(map[string]any)
		attrs[s["variant_id"].(string)], _ = s["attrs"].([]any)
	}
	if want := map[string][]any{"a1": {"color:do", "capacity:512gb"}, "a3": {"color:xam"}}; !reflect.DeepEqual(attrs, want) {
		t.Errorf("attrs = %v, want %v", attrs, want)
	}
	for color, found := range map[string]bool{"do": true, "den": false, "trang": false} {
		if got := ids(srch(t, idx, map[string]string{"sku.color": color}))["a"]; got != found {
			t.Errorf("sku.color=%s finds the listing = %v, want %v", color, got, found)
		}
	}

	again := phone("a", 30, nil, sku("a1", 3, "color:do"))
	again.TagsPending = true
	upsert(t, idx, again)
	if got := ids(srch(t, idx, map[string]string{"sku.color": "do", "sku.capacity": "512gb"})); !got["a"] {
		t.Error("a second outage lost the stored capacity")
	}
	none := phone("a", 40, nil)
	none.TagsPending = true
	upsert(t, idx, none)
	if _, has := mustSource(t, url, name, "a")["skus"]; has {
		t.Error("a listing without variants keeps none, also during an outage")
	}
}

func TestIT_Options_OutageKeepsNewerVariantStock(t *testing.T) {
	idx, _, _ := readyIndex(t)
	upsert(t, idx, phone("a", 10, nil, sku("a1", 3, "color:do")))
	if err := idx.UpdateStockWithVariants(t.Context(), "a", 0, 30, []index.VariantStock{{ID: "a1", Stock: 0}}); err != nil {
		t.Fatal(err)
	}
	pending := phone("a", 20, nil, sku("a1", 3, "color:do"))
	pending.TagsPending = true
	upsert(t, idx, pending)
	if got := ids(srch(t, idx, map[string]string{"sku.color": "do"})); got["a"] {
		t.Error("an older listing event brought a sold-out variant back")
	}
}
