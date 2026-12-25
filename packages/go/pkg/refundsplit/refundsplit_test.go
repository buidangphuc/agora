package refundsplit_test

import (
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/packages/go/pkg/refundsplit"
)

func TestAnySplitClosesBothParts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		money, xu := rapid.Int64Range(0, 1<<50).Draw(t, "money"), rapid.Int64Range(0, 1<<50).Draw(t, "xu")
		var before, sumMoney, sumXu int64
		for before < money+xu {
			amount := rapid.Int64Range(1, money+xu-before).Draw(t, "amount")
			m, x := refundsplit.Split(money, xu, before, amount)
			if m < 0 || x < 0 || m+x != amount {
				t.Fatalf("a refund of %d after %d gives %d dong and %d xu", amount, before, m, x)
			}
			before += amount
			sumMoney += m
			sumXu += x
			if sumMoney > money || sumXu > xu {
				t.Fatalf("%d dong and %d xu of %d and %d are refunded", sumMoney, sumXu, money, xu)
			}
		}
		if sumMoney != money || sumXu != xu {
			t.Fatalf("all refunds give %d dong and %d xu, want %d and %d", sumMoney, sumXu, money, xu)
		}
	})
}

func TestASplitRoundsTheXuDown(t *testing.T) {
	for _, tc := range []struct{ money, xu, before, amount, wantMoney, wantXu int64 }{
		{60000, 40000, 0, 50000, 30000, 20000},
		{60000, 40000, 50000, 50000, 30000, 20000},
		{2, 1, 0, 1, 1, 0},
		{2, 1, 1, 1, 1, 0},
		{2, 1, 2, 1, 0, 1},
		{500, 0, 0, 200, 200, 0},
		{0, 500, 100, 200, 0, 200},
	} {
		if m, x := refundsplit.Split(tc.money, tc.xu, tc.before, tc.amount); m != tc.wantMoney || x != tc.wantXu {
			t.Errorf("%+v gives %d dong and %d xu", tc, m, x)
		}
	}
}

func TestAShareStaysInsideItsPart(t *testing.T) {
	for _, tc := range []struct{ part, refunded, value, want int64 }{
		{100, 50, 200, 25},
		{100, 0, 200, 0},
		{100, -1, 200, 0},
		{0, 50, 200, 0},
		{100, 300, 200, 100},
		{100, 0, 0, 100},
		{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64, math.MaxInt64 - 1},
	} {
		if got := refundsplit.Share(tc.part, tc.refunded, tc.value); got != tc.want {
			t.Errorf("Share(%d, %d, %d) = %d, want %d", tc.part, tc.refunded, tc.value, got, tc.want)
		}
	}
}
