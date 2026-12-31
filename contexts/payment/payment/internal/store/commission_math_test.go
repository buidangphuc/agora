package store_test

import (
	"math"
	"math/big"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

func bigCommission(base, bps int64) int64 {
	n := new(big.Int).Mul(big.NewInt(base), big.NewInt(bps))
	n.Add(n, big.NewInt(5000))
	return n.Div(n, big.NewInt(10000)).Int64()
}

func floorShare(part, refunded, paid int64) int64 {
	if refunded >= paid {
		return part
	}
	num := new(big.Int).Mul(big.NewInt(part), big.NewInt(refunded))
	return num.Div(num, big.NewInt(paid)).Int64()
}

func TestCommissionAmount_RoundsHalfUpToWholeVND(t *testing.T) {
	// scenario: Commission rounds half up to whole VND
	cases := []struct {
		name      string
		base, bps int64
		want      int64
	}{
		{"half rounds up", 100010, 500, 5001},
		{"below half rounds down", 100001, 500, 5000},
		{"exact", 280000, 500, 14000},
		{"platform voucher outside base", 300000, 500, 15000},
		{"max rate", 100000, 3000, 30000},
		{"rate zero", 100000, 0, 0},
		{"zero base", 0, 500, 0},
		{"negative base is clamped to zero", -100, 500, 0},
		{"just under half", 9, 500, 0},
		{"exactly half", 10, 500, 1},
		{"tiny base", 5, 500, 0},
		{"one bps", 10000, 1, 1},
		{"one bps rounds down", 4999, 1, 0},
		{"one bps rounds up", 5000, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := books.CommissionAmount(tc.base, tc.bps); got != tc.want {
				t.Fatalf("CommissionAmount(%d, %d) = %d, want %d", tc.base, tc.bps, got, tc.want)
			}
		})
	}
}

func TestCommissionAmount_DoesNotOverflow(t *testing.T) {
	// scenario: Commission rounds half up to whole VND
	for _, base := range []int64{math.MaxInt64, math.MaxInt64 / 2, 1 << 62, 1_000_000_000_000_000_000} {
		for _, bps := range []int64{1, 500, 3000} {
			if got, want := books.CommissionAmount(base, bps), bigCommission(base, bps); got != want {
				t.Fatalf("CommissionAmount(%d, %d) = %d, want %d", base, bps, got, want)
			}
		}
	}
}
