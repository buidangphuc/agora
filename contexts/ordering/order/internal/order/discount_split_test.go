package order

import (
	"slices"
	"testing"
)

func TestBundleDiscountKeepsEveryLineAtOrAboveZero(t *testing.T) {
	for _, tc := range []struct {
		name        string
		prices      []int64
		bundlePrice int64
		qty         int32
		want        []int64
	}{
		{"one dong moves back one line", []int64{100_000, 100_000, 1}, 1, 1, []int64{99_999, 100_000, 1}},
		{"the rest moves back over two full lines", []int64{100_000, 100_000, 1, 1}, 1, 1, []int64{99_999, 100_000, 1, 1}},
		{"the last line keeps a rest that fits", []int64{10_000, 10_000, 10_000}, 29_999, 1, []int64{0, 0, 1}},
		{"billion dong lines", []int64{1_000_000_000, 1_000_000_000}, 1_800_000_000, 50, []int64{5_000_000_000, 5_000_000_000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sum int64
			for _, p := range tc.prices {
				sum += p
			}
			if got := allocateBundleDiscount(tc.prices, sum, tc.bundlePrice, tc.qty); !slices.Equal(got, tc.want) {
				t.Fatalf("discounts = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPlatformDiscountOfBillionDongShopsIsSplitBySubtotal(t *testing.T) {
	r := quoteSvc(t).quoteCheckout(quoteInput{province: quoteProvince, platformDiscount: 5_000_000_000, groups: []quoteGroupInput{
		{sellerID: "A", itemsSubtotal: 4_000_000_000},
		{sellerID: "B", itemsSubtotal: 6_000_000_000},
	}})
	if a, b := quoteGroupFor(t, r, "A").platformDiscount, quoteGroupFor(t, r, "B").platformDiscount; a != 2_000_000_000 || b != 3_000_000_000 {
		t.Fatalf("shares = %d/%d, want 2000000000/3000000000", a, b)
	}
}

func TestPlatformDiscountRestMovesToTheNextShopWithRoom(t *testing.T) {
	r := quoteSvc(t).quoteCheckout(quoteInput{province: quoteProvince, platformDiscount: 1_799_999, groups: []quoteGroupInput{
		{sellerID: "A", itemsSubtotal: 600_000},
		{sellerID: "B", itemsSubtotal: 600_000},
		{sellerID: "C", itemsSubtotal: 600_000},
	}})
	want := map[string]int64{"A": 600_000, "B": 600_000, "C": 599_999}
	for seller, share := range want {
		if g := quoteGroupFor(t, r, seller); g.platformDiscount != share || g.totalAmount != 600_000-share {
			t.Errorf("%s share = %d total = %d, want %d/%d", seller, g.platformDiscount, g.totalAmount, share, 600_000-share)
		}
	}
	if r.totalAmount != 1 {
		t.Errorf("checkout total = %d, want 1", r.totalAmount)
	}
}
