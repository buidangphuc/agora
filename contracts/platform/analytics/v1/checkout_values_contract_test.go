package analyticsv1_test

import (
	"maps"
	"testing"
)

func TestShippingTierNamesTheTiersOfTheCheckout(t *testing.T) {
	fd, _ := dsFile(t, dsAnalyticsProto)
	ed := fd.Enums().ByName("ShippingTier")
	if ed == nil {
		t.Fatal("enum ShippingTier missing")
	}
	got := map[string]int{}
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		got[string(v.Name())] = int(v.Number())
	}
	want := map[string]int{"SHIPPING_TIER_UNSPECIFIED": 0, "SHIPPING_TIER_FREE": 1, "SHIPPING_TIER_STANDARD": 2}
	if !maps.Equal(got, want) {
		t.Errorf("ShippingTier = %v, want %v", got, want)
	}
}
