package variantoptions_test

import (
	"strings"
	"testing"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestListedGroupsAndValues(t *testing.T) {
	list := variantoptions.List()
	if list.CustomTextMaxLength != 50 {
		t.Errorf("customTextMaxLength = %d, want 50", list.CustomTextMaxLength)
	}
	ids := map[string]bool{}
	for _, g := range list.Groups {
		ids[g.ID] = true
		if variantoptions.GroupID(variantoptions.GroupEnum(g.ID)) != g.ID {
			t.Errorf("group %q has no contract enum", g.ID)
		}
	}
	for n := range listingv1.VariantOptionGroup_name {
		e := listingv1.VariantOptionGroup(n)
		if id := variantoptions.GroupID(e); (e == listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_UNSPECIFIED) != (id == "") || id != "" && !ids[id] {
			t.Errorf("enum %s maps to group %q", e, id)
		}
	}

	for group, want := range map[string]map[string]string{
		"color": {"den": "Đen", "do": "Đỏ", "hong": "Hồng", "xam": "Xám", "xanh-la": "Xanh lá", "xanh-navy": "Xanh navy", "titan-tu-nhien": "Titan tự nhiên"},
		"size":  {"s": "S", "l": "L", "3xl": "3XL", "39": "39"},
	} {
		for slug, label := range want {
			if got, ok := list.Label(group, slug); !ok || got != label {
				t.Errorf("Label(%s, %s) = %q, %v, want %q", group, slug, got, ok, label)
			}
		}
	}
	for _, unknown := range [][2]string{{"color", "l"}, {"size", "do"}, {"color", ""}, {"capacity", "256gb"}} {
		if _, ok := list.Label(unknown[0], unknown[1]); ok {
			t.Errorf("Label(%v) is known", unknown)
		}
	}
}

func TestValuesDependOnTheCategory(t *testing.T) {
	list := variantoptions.List()
	for _, tc := range []struct {
		group, slug, category string
		want                  bool
	}{
		{"size", "l", "cat-fashion", true},
		{"size", "39", "cat-fashion", true},
		{"size", "l", "cat-electronics", false},
		{"size", "l", "", false},
		{"color", "do", "cat-fashion", true},
		{"color", "do", "cat-electronics", true},
		{"color", "do", "cat-food", false},
		{"color", "titan-tu-nhien", "cat-electronics", true},
		{"color", "titan-tu-nhien", "cat-fashion", false},
		{"color", "khong-co", "cat-fashion", false},
	} {
		if got := list.Allows(tc.group, tc.slug, tc.category); got != tc.want {
			t.Errorf("Allows(%s, %s, %q) = %v, want %v", tc.group, tc.slug, tc.category, got, tc.want)
		}
	}
}

func TestParseRefusesABrokenList(t *testing.T) {
	const ok = `{"customTextMaxLength":50,"groups":[{"id":"color","label":"Màu","sets":[{"id":"a","categories":["c"],"values":[{"slug":"do","label":"Đỏ"}]},{"id":"b","categories":["c"],"values":[{"slug":"den","label":"Đen"}]}]}]}`
	if _, err := variantoptions.Parse([]byte(ok)); err != nil {
		t.Fatalf("valid list: %v", err)
	}
	for name, change := range map[string][3]string{
		"repeated slug":   {`"slug":"den"`, `"slug":"do"`, "do"},
		"no label":        {`"label":"Đen"`, `"label":" "`, "den"},
		"malformed slug":  {`"slug":"den"`, `"slug":"Den Nham"`, "Den Nham"},
		"no category":     {`"id":"b","categories":["c"]`, `"id":"b","categories":[]`, "b"},
		"unknown group":   {`"id":"color"`, `"id":"capacity"`, "capacity"},
		"unknown field":   {`"slug":"den"`, `"slugs":"den"`, "slugs"},
		"no text maximum": {`"customTextMaxLength":50`, `"customTextMaxLength":0`, "customTextMaxLength"},
	} {
		_, err := variantoptions.Parse([]byte(strings.Replace(ok, change[0], change[1], 1)))
		if err == nil || !strings.Contains(err.Error(), change[2]) {
			t.Errorf("%s: err = %v, want one that names %q", name, err, change[2])
		}
	}
}

func TestEveryCategoryHasASizeList(t *testing.T) {
	list := variantoptions.List()
	for category, slug := range map[string]string{
		"cat-electronics": "256gb", "cat-fashion": "l", "cat-home": "160x200cm", "cat-beauty": "100ml",
		"cat-sports": "39", "cat-books": "a5", "cat-appliances": "5l", "cat-food": "500g",
	} {
		if !list.Allows("size", slug, category) {
			t.Errorf("size %s is not listed for %s", slug, category)
		}
	}
	if !list.Allows("color", "do", "cat-food") {
		t.Error("food has no colour list")
	}
}
