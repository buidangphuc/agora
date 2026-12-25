package order

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

func TestXuSplitIsExactAndNeverExceedsAnOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		limit := rapid.SampledFrom([]int64{5, 1000, 10_000_000_000_000}).Draw(t, "limit")
		payable := rapid.SliceOfN(rapid.Int64Range(0, limit), 1, 20).Draw(t, "payable")
		var total int64
		for _, p := range payable {
			total += p
		}
		amount := total
		if !rapid.Bool().Draw(t, "all of it") {
			amount = rapid.Int64Range(0, total).Draw(t, "xu")
		}
		shares := splitXu(amount, payable)
		var sum int64
		for i, s := range shares {
			if s < 0 || s > payable[i] {
				t.Fatalf("share %d of an order of %d", s, payable[i])
			}
			sum += s
		}
		if sum != amount {
			t.Fatalf("%v sum to %d, want %d", shares, sum, amount)
		}
	})
}

func TestXuSplitGivesTheRestToTheLargestFractions(t *testing.T) {
	for _, tc := range []struct {
		amount        int64
		payable, want []int64
	}{
		{10001, []int64{33333, 33333, 33334}, []int64{3334, 3333, 3334}},
		{1, []int64{10, 10, 10}, []int64{1, 0, 0}},
		{100000, []int64{33333, 33333, 33334}, []int64{33333, 33333, 33334}},
		{5, []int64{0, 5}, []int64{0, 5}},
		{0, []int64{7}, []int64{0}},
	} {
		if got := splitXu(tc.amount, tc.payable); !slices.Equal(got, tc.want) {
			t.Errorf("splitXu(%d, %v) = %v, want %v", tc.amount, tc.payable, got, tc.want)
		}
	}
}
