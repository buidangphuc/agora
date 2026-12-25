package order

import (
	"fmt"
	"math/big"
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

func drawQuoteInput(t *rapid.T, maxSubtotal int64) quoteInput {
	in := quoteInput{province: quoteProvince}
	var total int64
	for i := range rapid.IntRange(1, 20).Draw(t, "shops") {
		subtotal := rapid.Int64Range(0, maxSubtotal).Draw(t, "subtotal")
		total += subtotal
		in.groups = append(in.groups, quoteGroupInput{
			sellerID:      fmt.Sprintf("shop-%02d", i),
			itemsSubtotal: subtotal,
			shopDiscount:  rapid.Int64Range(0, subtotal).Draw(t, "shopDiscount"),
		})
	}
	in.platformDiscount = rapid.Int64Range(0, total).Draw(t, "platformDiscount")
	return in
}

func requirePlatformDiscountFollowsTheSubtotals(t *rapid.T, svc *OrderService, in quoteInput) {
	got := svc.quoteCheckout(in)
	if len(got.groups) != len(in.groups) {
		t.Fatalf("groups = %d, want %d", len(got.groups), len(in.groups))
	}
	var cart int64
	bySeller := map[string]quoteGroupInput{}
	for _, g := range in.groups {
		cart += g.itemsSubtotal
		bySeller[g.sellerID] = g
	}
	var shares, payable int64
	capped := false
	for _, g := range got.groups {
		want := bySeller[g.sellerID]
		shares += g.platformDiscount
		if g.platformDiscount < 0 {
			t.Fatalf("%s has a negative platform share %d", g.sellerID, g.platformDiscount)
		}
		if g.platformDiscount > want.itemsSubtotal {
			t.Fatalf("%s platform share %d exceeds its items %d", g.sellerID, g.platformDiscount, want.itemsSubtotal)
		}
		if cart > 0 && g.totalAmount > 0 {
			exact := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(in.platformDiscount), big.NewInt(want.itemsSubtotal)), big.NewInt(cart))
			diff := new(big.Rat).Sub(new(big.Rat).SetInt64(g.platformDiscount), exact)
			if diff.Abs(diff).Cmp(new(big.Rat).SetInt64(int64(len(in.groups)))) >= 0 {
				t.Fatalf("%s platform share = %d, exact pro-rata share %s", g.sellerID, g.platformDiscount, exact.FloatString(2))
			}
		}
		capped = capped || g.totalAmount == 0
		due := want.itemsSubtotal + g.shippingFee - want.shopDiscount - g.platformDiscount
		if g.totalAmount != due || due < 0 {
			t.Fatalf("%s total = %d, want %d", g.sellerID, g.totalAmount, due)
		}
		payable += due
	}
	if shares > in.platformDiscount || (shares < in.platformDiscount && !capped) {
		t.Fatalf("platform shares sum to %d, want the voucher discount %d", shares, in.platformDiscount)
	}
	if got.itemsSubtotal != cart || got.totalAmount != payable {
		t.Fatalf("quote items=%d total=%d, want items=%d total=%d", got.itemsSubtotal, got.totalAmount, cart, payable)
	}

	shuffled := in
	shuffled.groups = rapid.Permutation(in.groups).Draw(t, "order")
	if again := svc.quoteCheckout(shuffled); !reflect.DeepEqual(again, got) {
		t.Fatalf("the order of the shops changes the quote:\n%+v\n%+v", got, again)
	}
}

func TestPlatformDiscountFollowsTheSubtotalsUpTo600MillionVNDPerShop(t *testing.T) {
	svc := quoteSvc(t)
	rapid.Check(t, func(t *rapid.T) {
		requirePlatformDiscountFollowsTheSubtotals(t, svc, drawQuoteInput(t, 600_000_000))
	})
}

func TestPlatformDiscountFollowsTheSubtotalsForEveryCart(t *testing.T) {
	svc := quoteSvc(t)
	rapid.Check(t, func(t *rapid.T) {
		requirePlatformDiscountFollowsTheSubtotals(t, svc, drawQuoteInput(t, 10_000_000_000_000))
	})
}

func TestPlatformDiscountNearTheCartTotalStaysWithinEveryShop(t *testing.T) {
	svc := quoteSvc(t)
	rapid.Check(t, func(t *rapid.T) {
		in := drawQuoteInput(t, 1_000)
		var cart int64
		for _, g := range in.groups {
			cart += g.itemsSubtotal
		}
		in.platformDiscount = max(0, cart-rapid.Int64Range(0, 20).Draw(t, "below the total"))
		requirePlatformDiscountFollowsTheSubtotals(t, svc, in)
	})
}
