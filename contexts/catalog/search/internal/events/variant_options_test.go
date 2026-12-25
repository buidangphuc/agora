package events_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const (
	colorGroup = listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_COLOR
	sizeGroup  = listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_SIZE
)

func listed(g listingv1.VariantOptionGroup, slug string) *listingv1.VariantOption {
	return &listingv1.VariantOption{Group: g, Choice: &listingv1.VariantOption_Value{Value: slug}}
}

func custom(g listingv1.VariantOptionGroup, text string) *listingv1.VariantOption {
	return &listingv1.VariantOption{Group: g, Choice: &listingv1.VariantOption_CustomText{CustomText: text}}
}

func indexed(t *testing.T, c taxonomy.Classifier, title string, variants ...*listingv1.Variant) index.ListingDoc {
	t.Helper()
	idx := &mockIndex{}
	ev := tagChanged(variants...)
	ev.Listing.Title = title
	if err := events.NewListingEventHandler(idx, nil, c)(t.Context(), rec(makeEnvelope(t, "platform.listing.v1.ListingChanged", ev))); err != nil {
		t.Fatal(err)
	}
	return idx.lastUpsertDoc
}

func TestColourAndSizeComeFromTheOptions(t *testing.T) {
	c := &taxonomy.MockClassifier{Result: taxonomy.Classification{
		FacetTags: []string{"feature:chong-nuoc"}, VariantTags: map[string][]string{"v1": {"capacity:512gb"}},
	}}
	doc := indexed(t, c, "Đèn bàn trang trí",
		&listingv1.Variant{Id: "v1", Name: "Đỏ / L", Sku: "BLACK-S", Price: 100, Stock: 3, Options: []*listingv1.VariantOption{listed(sizeGroup, "l"), listed(colorGroup, "do")}},
		&listingv1.Variant{Id: "v2", Name: "Đỏ", Options: []*listingv1.VariantOption{custom(colorGroup, "Đỏ")}},
		&listingv1.Variant{Id: "v3", Options: []*listingv1.VariantOption{listed(colorGroup, "mau-la"), listed(99, "l")}},
	)
	want := []index.SkuDoc{
		{VariantID: "v1", SkuCode: "BLACK-S", Name: "Đỏ / L", Price: 100, Stock: 3, InStock: true, Attrs: []string{"capacity:512gb", "color:do", "size:l"}},
		{VariantID: "v2", Name: "Đỏ", Attrs: []string{}},
		{VariantID: "v3", Attrs: []string{}},
	}
	if !reflect.DeepEqual(doc.SKUs, want) {
		t.Errorf("skus = %+v, want %+v", doc.SKUs, want)
	}
	if !reflect.DeepEqual(doc.FacetTags, []string{"feature:chong-nuoc"}) {
		t.Errorf("facet_tags = %v", doc.FacetTags)
	}
}

func TestOptionsAreIndexedWithoutTheClassifier(t *testing.T) {
	v := &listingv1.Variant{Id: "v1", Name: "Đỏ", Price: 100, Stock: 3, Options: []*listingv1.VariantOption{listed(colorGroup, "do")}}
	want := []index.SkuDoc{{VariantID: "v1", Name: "Đỏ", Price: 100, Stock: 3, InStock: true, Attrs: []string{"color:do"}}}
	for name, c := range map[string]taxonomy.Classifier{"down": &taxonomy.MockClassifier{Err: errors.New("ai down")}, "not configured": nil} {
		if doc := indexed(t, c, "Áo thun", v); !reflect.DeepEqual(doc.SKUs, want) || doc.TagsPending != (c != nil) {
			t.Errorf("%s: skus = %+v pending = %v, want %+v", name, doc.SKUs, doc.TagsPending, want)
		}
	}
}
