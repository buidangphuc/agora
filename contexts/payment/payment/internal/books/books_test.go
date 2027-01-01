package books_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	byProvider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
	inCash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	undoReturn = orderv1.UndoKind_UNDO_KIND_RETURN
	undoGood   = orderv1.UndoKind_UNDO_KIND_GOODWILL
	undoCancel = orderv1.UndoKind_UNDO_KIND_CANCEL
	bySeller   = orderv1.UndoBearer_UNDO_BEARER_SELLER
	byAgora    = orderv1.UndoBearer_UNDO_BEARER_AGORA
)

func amounts(t *testing.T, b books.Batch, ok bool) map[books.Account]int64 {
	t.Helper()
	if !ok {
		t.Fatal("no batch")
	}
	out := map[books.Account]int64{}
	var sum int64
	for _, l := range b.Lines {
		if l.Amount == 0 {
			t.Errorf("%s: a line of 0 for %s", b.ID, l.Account)
		}
		if _, dup := out[l.Account]; dup {
			t.Errorf("%s: two lines for %s", b.ID, l.Account)
		}
		out[l.Account] = l.Amount
		sum += l.Amount
	}
	if sum != 0 {
		t.Errorf("%s sums to %d", b.ID, sum)
	}
	return out
}

func want(t *testing.T, what string, got, expected map[books.Account]int64) {
	t.Helper()
	if !maps.Equal(got, expected) {
		t.Errorf("%s = %v, want %v", what, got, expected)
	}
}

type row = map[books.Account]int64

func TestTheWorkedOrderInBatches(t *testing.T) {
	sale := books.Sale{OrderID: "o", SellerID: "s", Money: 392000, Xu: 37000, Voucher: 50000, Commission: 22350, RateBps: 500}
	base := books.Undo{OrderID: "o", SellerID: "s", Channel: byProvider, BorneBy: bySeller, OrderValue: 429000, GoodsPaid: 397000}
	first, goodwill, rest := base, base, base
	first.ID, first.Kind = "return:1", undoReturn
	first.Goods, first.Money, first.Xu, first.Voucher, first.VoucherGoods, first.GoodsUndone = 82396, 75290, 7106, 10377, 10377, 82396
	goodwill.ID, goodwill.Kind, goodwill.Before = "rpc:2", undoGood, 82396
	goodwill.Goods, goodwill.Money, goodwill.Xu, goodwill.Voucher, goodwill.VoucherGoods, goodwill.GoodsUndone = 20000, 18275, 1725, 2519, 2519, 102396
	rest.ID, rest.Kind, rest.Before, rest.AllGoodsUndone = "return:3", undoReturn, 102396, true
	rest.Goods, rest.Shipping, rest.Money, rest.Xu, rest.Voucher, rest.VoucherGoods, rest.GoodsUndone = 294604, 32000, 298435, 28169, 37104, 37104, 397000

	total := row{}
	add := func(what string, b books.Batch, ok bool, expected row) {
		got := amounts(t, b, ok)
		want(t, what, got, expected)
		for a, v := range got {
			total[a] += v
		}
	}
	b, ok := sale.Batch()
	add("the sale", b, ok, row{books.Seller: 456650, books.Commission: 22350, books.VoucherCost: -50000, books.XuCost: -37000, books.BuyerMoney: -392000})
	b, ok = first.Batch(22350)
	add("the return", b, ok, row{books.Seller: -88135, books.Commission: -4638, books.VoucherCost: 10377, books.XuCost: 7106, books.BuyerMoney: 75290})
	b, ok = goodwill.Batch(22350)
	add("the goodwill refund", b, ok, row{books.Seller: -21393, books.Commission: -1126, books.VoucherCost: 2519, books.XuCost: 1725, books.BuyerMoney: 18275})
	b, ok = rest.Batch(22350)
	add("the rest", b, ok, row{books.Seller: -347122, books.Commission: -16586, books.VoucherCost: 37104, books.XuCost: 28169, books.BuyerMoney: 298435})
	for a, v := range total {
		if v != 0 {
			t.Errorf("%s ends at %d", a, v)
		}
	}
	if !rest.EndsOrder() || first.EndsOrder() || goodwill.EndsOrder() {
		t.Error("only the return of the rest ends the order")
	}

	goodwill.BorneBy = byAgora
	b, ok = goodwill.Compensation(21393)
	want(t, "the compensation", amounts(t, b, ok), row{books.Seller: 21393, books.Compensation: -21393})
	b, ok = rest.CompensationBack(21393)
	want(t, "taken back", amounts(t, b, ok), row{books.Seller: -21393, books.Compensation: 21393})

	cod := books.Sale{OrderID: "c", SellerID: "s", Money: 392000, Xu: 37000, Voucher: 50000, Commission: 22350, Cash: true}
	b, ok = cod.Batch()
	want(t, "the cash sale", amounts(t, b, ok), row{books.Seller: 87000, books.VoucherCost: -50000, books.XuCost: -37000})
	cash := first
	cash.OrderID, cash.Channel = "c", inCash
	b, ok = cash.Batch(0)
	want(t, "the cash return", amounts(t, b, ok), row{books.Seller: -17483, books.VoucherCost: 10377, books.XuCost: 7106})

	plain := books.Undo{ID: "rpc:p", OrderID: "p", SellerID: "s", Kind: undoGood, Channel: inCash, BorneBy: byAgora, Money: 20000, Goods: 20000}
	b, ok = plain.CompensationCash()
	want(t, "the cash of a compensation", amounts(t, b, ok), row{books.Seller: 20000, books.Compensation: -20000})
	if _, ok := plain.Batch(0); ok {
		t.Error("a cash undo without xu and voucher has no batch")
	}
	ending := books.Undo{ID: "return:p", OrderID: "p", SellerID: "s", Kind: undoReturn, Channel: inCash, BorneBy: bySeller}
	b, ok = ending.CompensationBack(20000)
	want(t, "taken back by the cash return", amounts(t, b, ok), row{books.Seller: -20000, books.Compensation: 20000})

	paid := books.Sale{OrderID: "v", SellerID: "s", Voucher: 130000, Commission: 5000}
	b, ok = paid.Batch()
	want(t, "the sale that a voucher paid", amounts(t, b, ok), row{books.Seller: 125000, books.Commission: 5000, books.VoucherCost: -130000})
	cancel := books.Undo{
		ID: "cancel:v", OrderID: "v", SellerID: "s", Kind: undoCancel, Channel: byProvider, BorneBy: bySeller,
		Voucher: 130000, VoucherGoods: 100000, AllGoodsUndone: true,
	}
	b, ok = cancel.Batch(5000)
	want(t, "its cancel", amounts(t, b, ok), row{books.Seller: -125000, books.Commission: -5000, books.VoucherCost: 130000})

	unpaid := cancel
	unpaid.Channel = orderv1.UndoChannel_UNDO_CHANNEL_NONE
	if _, ok := unpaid.Batch(0); ok {
		t.Error("an unpaid cancel has a batch")
	}
}

func TestNoTwoBatchesShareAKey(t *testing.T) {
	var keys []string
	add := func(b books.Batch, ok bool) {
		if ok {
			keys = append(keys, b.ID)
		}
	}
	words := []string{"rpc:X", "rpc:X:compensation", "rpc:X:compensation-cash"}
	for _, id := range words {
		u := books.Undo{ID: id, OrderID: id, SellerID: "s", Channel: byProvider, Money: 1, Goods: 1}
		add(u.Batch(0))
		add(u.Compensation(1))
		add(u.CompensationCash())
		add(u.CompensationBack(1))
		add(books.Sale{OrderID: id, SellerID: "s", Money: 1}.Batch())
		add(books.PayoutBatch(id, "s", 1), true)
		add(books.PayoutBackBatch(id, "s", 1), true)
		add(books.FeeBatch("s", id, 1), true)
		add(books.CorrectionBatch(books.KindAdjustment, id, "s", id, 1), true)
	}
	if len(keys) != 9*len(words) {
		t.Fatalf("built %d batches, want %d", len(keys), 9*len(words))
	}
	sorted := slices.Sorted(slices.Values(keys))
	if unique := slices.Compact(slices.Clone(sorted)); len(unique) != len(sorted) {
		t.Errorf("keys repeat: %v", sorted)
	}
}

func TestTheBatchesOfTheSellersMoney(t *testing.T) {
	for _, c := range []struct {
		name, id, reference, order string
		kind                       books.Kind
		batch                      books.Batch
		lines                      row
	}{
		{
			"an unclaimed payout", "payout:p:back", "p", "", books.KindPayoutUnclaimed,
			books.PayoutUnclaimedBatch("p", "s", 500),
			row{books.Adjustment: 500, books.Bank: -500},
		},
		{
			"a correction into the wallet", "adjustment:a", "a", "o", books.KindAdjustment,
			books.CorrectionBatch(books.KindAdjustment, "a", "s", "o", 300),
			row{books.Seller: 300, books.Adjustment: -300},
		},
		{
			"a correction out of the wallet", "adjustment:a", "a", "", books.KindAdjustment,
			books.CorrectionBatch(books.KindAdjustment, "a", "s", "", -300),
			row{books.Seller: -300, books.Adjustment: 300},
		},
		{
			"a repayment", "adjustment:a", "a", "", books.KindRepayment,
			books.CorrectionBatch(books.KindRepayment, "a", "s", "", 200),
			row{books.Seller: 200, books.Bank: -200},
		},
		{
			"a write-off", "adjustment:a", "a", "", books.KindWriteOff,
			books.CorrectionBatch(books.KindWriteOff, "a", "s", "", 100),
			row{books.Seller: 100, books.Adjustment: -100},
		},
	} {
		b := c.batch
		want(t, c.name, amounts(t, b, true), c.lines)
		if b.ID != c.id || b.Kind != c.kind || b.SellerID != "s" || b.ReferenceID != c.reference || b.OrderID != c.order {
			t.Errorf("%s = %+v", c.name, b)
		}
	}
}
