package store

import "testing"

func TestRefundTargetsFollowTheGoods(t *testing.T) {
	sale := PaymentTransaction{Amount: 392000, XuAmount: 37000}
	sums := func(valueUndone, goodsUndone, voucherUndone int64, all bool) *UndoSums {
		return &UndoSums{GoodsPaid: 397000, GoodsUndone: goodsUndone, VoucherUndone: voucherUndone, AllGoods: all, ValueUndone: valueUndone}
	}
	for _, c := range []struct {
		name                    string
		tx                      PaymentTransaction
		credit, commission      int64
		refunded                int64
		undo                    *UndoSums
		wantCommission, voucher int64
	}{
		{"the partial return", sale, 479000, 22350, 82396, sums(82396, 82396, 10377, false), 4638, 10377},
		{"the return of the rest", sale, 479000, 22350, 429000, sums(429000, 397000, 50000, true), 22350, 50000},
		{"the direct refund", sale, 479000, 22350, 100000, nil, 5209, 11655},
		{"the return after the direct refund", sale, 479000, 22350, 182396, sums(182396, 182396, 22971, false), 10268, 22971},
		{"the same return without an undo", sale, 479000, 22350, 82396, nil, 4292, 9603},
		{"an unseen direct refund", sale, 479000, 22350, 429000, sums(200000, 200000, 25188, false), 22350, 50000},
		{"an unseen direct refund that leaves a rest", sale, 479000, 22350, 397000, sums(197000, 197000, 24811, false), 22350, 50000},
		{"a partial return after an unseen direct refund", sale, 479000, 22350, 182396, sums(82396, 82396, 10377, false), 10268, 22971},
		{"an unseen direct refund above the goods", sale, 479000, 22350, 420000, sums(197000, 197000, 24811, false), 22350, 50000},
		{"an unseen direct refund below the voucher of the event", sale, 479000, 22350, 82397, sums(82396, 82396, 20000, false), 4638, 20000},
		{"the free order", PaymentTransaction{}, 130000, 5000, 0, &UndoSums{VoucherUndone: 130000, AllGoods: true}, 5000, 130000},
		{"all shipping refunded, vouchers paid the goods", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{ValueUndone: 30000}, 0, 0},
		{"the undo that closes goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{VoucherUndone: 100000, AllGoods: true, ValueUndone: 30000}, 5000, 100000},
		{"an unseen direct refund completes a payment of goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{ValueUndone: 29000}, 5000, 100000},
		{"a direct refund of goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, nil, 5000, 100000},
		{"shipping only, goods kept", sale, 479000, 22350, 1000, &UndoSums{ValueUndone: 1000}, 0, 0},
		{"shipping only, an unseen direct refund", sale, 479000, 22350, 11000, &UndoSums{ValueUndone: 1000}, 0, 0},
		{"shipping only, all goods", sale, 479000, 22350, 1000, &UndoSums{VoucherUndone: 60000, AllGoods: true, ValueUndone: 1000}, 22350, 50000},
	} {
		commission, voucher := refundTargets(c.tx, c.credit, c.commission, c.refunded, c.refunded, Refund{Undo: c.undo})
		if commission != c.wantCommission || voucher != c.voucher {
			t.Errorf("%s: commission %d and voucher %d, want %d and %d", c.name, commission, voucher, c.wantCommission, c.voucher)
		}
	}
}

func TestRefundTargetsCountNoMoreThanTheDirectRefundsAsUnseen(t *testing.T) {
	sale := PaymentTransaction{Amount: 392000, XuAmount: 37000}
	undo := &UndoSums{GoodsPaid: 397000, GoodsUndone: 50000, VoucherUndone: 6297, ValueUndone: 50000}
	for _, c := range []struct{ direct, commission, voucher int64 }{{0, 2814, 6297}, {10000, 3377, 7556}, {200000, 10246, 22921}} {
		commission, voucher := refundTargets(sale, 479000, 22350, 182000, c.direct, Refund{Undo: undo})
		if commission != c.commission || voucher != c.voucher {
			t.Errorf("%d direct: commission %d and voucher %d, want %d and %d", c.direct, commission, voucher, c.commission, c.voucher)
		}
	}
}
