package store

import "testing"

func TestRefundTargetsFollowTheGoods(t *testing.T) {
	sale := PaymentTransaction{Amount: 392000, XuAmount: 37000}
	sums := func(goodsUndone, voucherUndone int64, all bool) *UndoSums {
		return &UndoSums{GoodsPaid: 397000, GoodsUndone: goodsUndone, VoucherUndone: voucherUndone, AllGoods: all}
	}
	for _, c := range []struct {
		name                    string
		tx                      PaymentTransaction
		credit, commission      int64
		refunded                int64
		undo                    *UndoSums
		wantCommission, voucher int64
	}{
		{"the partial return", sale, 479000, 22350, 82396, sums(82396, 10377, false), 4638, 10377},
		{"the return of the rest", sale, 479000, 22350, 429000, sums(397000, 50000, true), 22350, 50000},
		{"the direct refund", sale, 479000, 22350, 100000, nil, 5209, 11655},
		{"the return after the direct refund", sale, 479000, 22350, 182396, sums(182396, 22971, false), 10268, 22971},
		{"the same return without an undo", sale, 479000, 22350, 82396, nil, 4292, 9603},
		{"an unseen direct refund", sale, 479000, 22350, 429000, sums(200000, 25188, false), 22350, 50000},
		{"the free order", PaymentTransaction{}, 130000, 5000, 0, &UndoSums{VoucherUndone: 130000, AllGoods: true}, 5000, 130000},
		{"shipping only, goods kept", sale, 479000, 22350, 1000, &UndoSums{VoucherUndone: 0}, 0, 0},
		{"shipping only, all goods", sale, 479000, 22350, 1000, &UndoSums{VoucherUndone: 60000, AllGoods: true}, 22350, 50000},
	} {
		commission, voucher := refundTargets(c.tx, c.credit, c.commission, c.refunded, Refund{Undo: c.undo})
		if commission != c.wantCommission || voucher != c.voucher {
			t.Errorf("%s: commission %d and voucher %d, want %d and %d", c.name, commission, voucher, c.wantCommission, c.voucher)
		}
	}
}
