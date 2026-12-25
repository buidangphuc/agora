package order

import (
	"errors"
	"testing"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestBundleIsValidOnlyWithSellableListingsAndARealDiscount(t *testing.T) {
	const published = listingv1.ListingStatus_LISTING_STATUS_PUBLISHED
	second := func(change func(*listingv1.Listing)) func([]*listingv1.Listing) []*listingv1.Listing {
		return func(ls []*listingv1.Listing) []*listingv1.Listing {
			change(ls[1])
			return ls
		}
	}
	for _, tc := range []struct {
		name    string
		price   int64
		qty     int32
		noStock bool
		change  func([]*listingv1.Listing) []*listingv1.Listing
		ok      bool
	}{
		{name: "one below the sum", price: 149999, qty: 1, ok: true},
		{name: "lowest price", price: 1, qty: 1, ok: true},
		{name: "equal to the sum", price: 150000, qty: 1},
		{name: "above the sum", price: 150001, qty: 1},
		{name: "free", price: 0, qty: 1},
		{name: "negative price", price: -1, qty: 1},
		{name: "last units", price: 120000, qty: 3, ok: true},
		{name: "one unit short", price: 120000, qty: 4},
		{name: "short but stock not asked", price: 120000, qty: 4, noStock: true, ok: true},
		{name: "draft", price: 120000, qty: 1, change: second(func(l *listingv1.Listing) { l.Status = listingv1.ListingStatus_LISTING_STATUS_DRAFT })},
		{name: "banned", price: 120000, qty: 1, change: second(func(l *listingv1.Listing) { l.Status = listingv1.ListingStatus_LISTING_STATUS_BANNED })},
		{name: "unknown status", price: 120000, qty: 1, change: second(func(l *listingv1.Listing) { l.Status = 0 })},
		{name: "another seller", price: 120000, qty: 1, change: second(func(l *listingv1.Listing) { l.SellerId = "s2" })},
		{name: "variants", price: 120000, qty: 1, change: second(func(l *listingv1.Listing) { l.Variants = []*listingv1.Variant{{Id: "v1"}} })},
		{name: "no listings", price: 120000, qty: 1, change: func([]*listingv1.Listing) []*listingv1.Listing { return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listings := []*listingv1.Listing{
				{Id: "a", SellerId: "s1", Status: published, Price: 100000, Stock: 9},
				{Id: "b", SellerId: "s1", Status: published, Price: 50000, Stock: 3},
			}
			if tc.change != nil {
				listings = tc.change(listings)
			}

			sum, err := validateBundle(&listingv1.Bundle{SellerId: "s1", BundlePrice: tc.price}, listings, tc.qty, !tc.noStock)

			if tc.ok && (err != nil || sum != 150000) {
				t.Fatalf("validateBundle = %d, %v; want 150000", sum, err)
			}
			if !tc.ok && (sum != 0 || !errors.Is(err, ErrBundleUnavailable)) {
				t.Fatalf("validateBundle = %d, %v; want ErrBundleUnavailable", sum, err)
			}
		})
	}
}
