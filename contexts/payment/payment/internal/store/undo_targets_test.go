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
		{"the free order", PaymentTransaction{}, 130000, 5000, 0, &UndoSums{VoucherUndone: 130000, AllGoods: true}, 5000, 130000},
		{"all shipping refunded, vouchers paid the goods", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{}, 0, 0},
		{"the undo that closes goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{VoucherUndone: 100000, AllGoods: true}, 5000, 100000},
		{"a direct refund of goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, nil, 5000, 100000},
		{"an earlier booked undo that closed goods that vouchers paid", PaymentTransaction{Amount: 30000}, 130000, 5000, 30000, &UndoSums{}, 5000, 100000},
		{"shipping only, goods kept", sale, 479000, 22350, 1000, &UndoSums{}, 0, 0},
		{"shipping only, all goods", sale, 479000, 22350, 1000, &UndoSums{VoucherUndone: 60000, AllGoods: true}, 22350, 50000},
	} {
		allGoods := c.name == "an earlier booked undo that closed goods that vouchers paid" || (c.undo != nil && c.undo.AllGoods)
		commission, voucher := refundTargets(c.tx, c.credit, c.commission, c.refunded, allGoods, Refund{Undo: c.undo})
		if commission != c.wantCommission || voucher != c.voucher {
			t.Errorf("%s: commission %d and voucher %d, want %d and %d", c.name, commission, voucher, c.wantCommission, c.voucher)
		}
	}
}
