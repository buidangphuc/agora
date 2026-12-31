package store_test

import (
	"math"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

func anyVND(low int64) *rapid.Generator[int64] {
	return rapid.OneOf(rapid.Int64Range(low, 30), rapid.Int64Range(low, 5_000_000), rapid.Int64Range(low, math.MaxInt64))
}

func TestCommissionIsTheNearestShareOfTheBaseAndGrowsWithIt(t *testing.T) {
	limitRapid(t, 2000, 30)
	rapid.Check(t, func(t *rapid.T) {
		base := anyVND(0).Draw(t, "base")
		smaller := rapid.Int64Range(0, base).Draw(t, "smaller base")
		rate := rapid.OneOf(rapid.Int64Range(0, 10000), rapid.SampledFrom([]int64{500, 1250, 5000})).Draw(t, "rate")
		got := books.CommissionAmount(base, rate)
		if want := nearestHalfUp(base, rate, 10000); got != want {
			t.Fatalf("commission of %d at %d bps = %d, want %d", base, rate, got, want)
		}
		if got < 0 || got > base {
			t.Fatalf("commission of %d at %d bps = %d, outside the base", base, rate, got)
		}
		if less := books.CommissionAmount(smaller, rate); less > got {
			t.Fatalf("commission at %d bps falls from %d to %d while the base grows from %d to %d", rate, less, got, smaller, base)
		}
	})
}

func TestAnySplitOfRefundsReturnsTheRoundedDownShareAndEndsAtTheTotal(t *testing.T) {
	limitRapid(t, 2000, 30)
	rapid.Check(t, func(t *rapid.T) {
		total := anyVND(0).Draw(t, "total")
		paid := anyVND(1).Draw(t, "paid")
		splits := rapid.IntRange(0, 6).Draw(t, "partial refunds")
		var refunded, returned int64
		for i := 0; i <= splits && refunded < paid; i++ {
			refund := paid - refunded
			if i < splits {
				refund = rapid.Int64Range(1, refund).Draw(t, "refund")
			}
			before := undocalc.Share(total, refunded, paid)
			refunded += refund
			after := undocalc.Share(total, refunded, paid)
			if want := floorShare(total, refunded, paid); after != want {
				t.Fatalf("share of %d after refunding %d of %d = %d, want %d", total, refunded, paid, after, want)
			}
			if after < before || after > total {
				t.Fatalf("share moves from %d to %d, outside a growing share of %d", before, after, total)
			}
			returned += after - before
		}
		if returned != total {
			t.Fatalf("a full refund of %d returns %d, want %d", paid, returned, total)
		}
	})
}
