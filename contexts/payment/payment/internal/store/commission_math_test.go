package store_test

import (
	"math"
	"math/big"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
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
			if got := store.CommissionAmount(tc.base, tc.bps); got != tc.want {
				t.Fatalf("CommissionAmount(%d, %d) = %d, want %d", tc.base, tc.bps, got, tc.want)
			}
		})
	}
}

func TestCommissionAmount_DoesNotOverflow(t *testing.T) {
	// scenario: Commission rounds half up to whole VND
	for _, base := range []int64{math.MaxInt64, math.MaxInt64 / 2, 1 << 62, 1_000_000_000_000_000_000} {
		for _, bps := range []int64{1, 500, 3000} {
			if got, want := store.CommissionAmount(base, bps), bigCommission(base, bps); got != want {
				t.Fatalf("CommissionAmount(%d, %d) = %d, want %d", base, bps, got, want)
			}
		}
	}
}

func TestRefundedPart_RoundsDown(t *testing.T) {
	// scenario: Cumulative rounding never exceeds the commission
	cases := []struct {
		name                       string
		commission, refunded, paid int64
		want                       int64
	}{
		{"40 percent", 14000, 124000, 310000, 5600},
		{"remainder", 14000, 310000, 310000, 14000},
		{"tiny share rounds to zero", 14000, 1, 310000, 0},
		{"nothing refunded", 14000, 0, 310000, 0},
		{"no commission", 0, 124000, 310000, 0},
		{"just under half", 1, 154999, 310000, 0},
		{"exactly half rounds down", 1, 155000, 310000, 0},
		{"all but one dong rounds down", 1, 309999, 310000, 0},
		{"a partial refund rounds down", 1, 2, 3, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := store.RefundedPart(tc.commission, tc.refunded, tc.paid); got != tc.want {
				t.Fatalf("RefundedPart(%d, %d, %d) = %d, want %d", tc.commission, tc.refunded, tc.paid, got, tc.want)
			}
		})
	}
}

func TestRefundedPart_CumulativeNeverExceedsCommissionAndEndsExact(t *testing.T) {
	// scenario: Cumulative rounding never exceeds the commission
	const commission, paid = 14000, 310000
	var prev int64
	for refunded := int64(1000); refunded <= paid; refunded += 1000 {
		got := store.RefundedPart(commission, refunded, paid)
		if got != floorShare(commission, refunded, paid) {
			t.Fatalf("RefundedPart(%d, %d, %d) = %d, want %d", commission, refunded, paid, got, floorShare(commission, refunded, paid))
		}
		if got < prev || got > commission {
			t.Fatalf("target %d after refunding %d is not monotonic within [0, %d] (prev %d)", got, refunded, commission, prev)
		}
		prev = got
	}
	if prev != commission {
		t.Fatalf("final target = %d, want %d", prev, commission)
	}
}

func TestRefundedPart_DoesNotOverflow(t *testing.T) {
	// scenario: Cumulative rounding never exceeds the commission
	cases := [][3]int64{
		{math.MaxInt64 / 2, math.MaxInt64 / 3, math.MaxInt64 / 2},
		{1 << 60, 1 << 61, 1 << 62},
		{math.MaxInt64 / 4, math.MaxInt64, math.MaxInt64},
	}
	for _, c := range cases {
		if got, want := store.RefundedPart(c[0], c[1], c[2]), floorShare(c[0], c[1], c[2]); got != want {
			t.Fatalf("RefundedPart(%d, %d, %d) = %d, want %d", c[0], c[1], c[2], got, want)
		}
	}
}

func TestRefundedPart_ValueZeroIsTheWholePart(t *testing.T) {
	// scenario: A zero commission writes no row
	for _, c := range []struct{ part, refunded, value, want int64 }{
		{14000, 100, 0, 14000},
		{14000, 0, 0, 14000},
		{0, 0, 0, 0},
		{14000, 100, -1, 0},
	} {
		if got := store.RefundedPart(c.part, c.refunded, c.value); got != c.want {
			t.Fatalf("RefundedPart(%d, %d, %d) = %d, want %d", c.part, c.refunded, c.value, got, c.want)
		}
	}
}

func TestRefundedPart_EqualsTheShareOfACodReturn(t *testing.T) {
	// scenario: The same partial return takes the same voucher share online and by cash on delivery
	const share, value = 1, 3
	var before int64
	for _, c := range []struct{ amount, want int64 }{{2, 0}, {1, 1}} {
		online := store.RefundedPart(share, before+c.amount, value) - store.RefundedPart(share, before, value)
		cod := undocalc.Share(share, before+c.amount, value) - undocalc.Share(share, before, value)
		if online != c.want || cod != c.want {
			t.Fatalf("%d returned after %d takes %d online and %d by cash, want %d", c.amount, before, online, cod, c.want)
		}
		before += c.amount
	}
}
