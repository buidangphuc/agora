package voucher

import (
	"math"
	"math/big"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func exactDiscount(v store.Voucher, subtotal int64) int64 {
	want := big.NewInt(v.DiscountValue)
	if v.DiscountType == discountTypePercent {
		want.Mul(want, big.NewInt(subtotal))
		want.Div(want, big.NewInt(100))
		if limit := big.NewInt(v.MaxDiscount); limit.Sign() > 0 && want.Cmp(limit) > 0 {
			want = limit
		}
	}
	if whole := big.NewInt(subtotal); want.Cmp(whole) > 0 {
		want = whole
	}
	return want.Int64()
}

func drawTerms(t *rapid.T) store.Voucher {
	v := store.Voucher{DiscountType: rapid.SampledFrom([]int32{discountTypePercent, discountTypeFixed}).Draw(t, "type")}
	if v.DiscountType == discountTypePercent {
		v.DiscountValue = rapid.Int64Range(1, 100).Draw(t, "percent")
		v.MaxDiscount = rapid.OneOf(rapid.Just(int64(0)), rapid.Int64Range(1, 1_000_000)).Draw(t, "max_discount")
		return v
	}
	v.DiscountValue = rapid.Int64Range(1, 10_000_000).Draw(t, "fixed")
	return v
}

func drawSubtotal(t *rapid.T, label string) int64 {
	return rapid.OneOf(
		rapid.Int64Range(0, 100_000_000),
		rapid.Int64Range(math.MaxInt64/100, math.MaxInt64),
	).Draw(t, label)
}

func TestDiscountIsTheExactCappedShareOfAnySubtotal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v, subtotal := drawTerms(t), drawSubtotal(t, "subtotal")
		got := computeDiscount(v, subtotal)
		if want := exactDiscount(v, subtotal); got != want {
			t.Fatalf("discount of %+v on %d = %d, want %d", v, subtotal, got, want)
		}
		if got < 0 || got > subtotal {
			t.Fatalf("discount %d is outside 0..%d", got, subtotal)
		}
	})
}

func TestDiscountNeverShrinksWhenTheSubtotalGrows(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v, a, b := drawTerms(t), drawSubtotal(t, "a"), drawSubtotal(t, "b")
		small, large := min(a, b), max(a, b)
		if ds, dl := computeDiscount(v, small), computeDiscount(v, large); ds > dl {
			t.Fatalf("%+v gives %d on %d but only %d on %d", v, ds, small, dl, large)
		}
	})
}
