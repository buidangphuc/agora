package rpc_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type settlementFixture struct {
	h  *rpc.Handler
	st *stores
}

func newSettlementFixture(t *testing.T) settlementFixture {
	t.Helper()
	st := newStores()
	return settlementFixture{h: newHandler(t, st.service(t, nil), permissiveAudit), st: st}
}

func (f settlementFixture) pay(t *testing.T, orderID string, amount int64, st store.PaymentStatus) store.PaymentTransaction {
	t.Helper()
	tx, err := f.st.payments.CreateTransaction(context.Background(), store.PaymentTransaction{
		OrderID: orderID, BuyerID: "buyer-S", Amount: amount, Status: st,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f settlementFixture) sale(t *testing.T, sale books.Sale) error {
	t.Helper()
	b, ok := sale.Batch()
	if !ok {
		t.Fatal("nothing to write")
	}
	_, err := f.st.ledger.Book(b)
	return err
}

func (f settlementFixture) credit(t *testing.T, sale books.Sale) {
	t.Helper()
	if err := f.sale(t, sale); err != nil {
		t.Fatal(err)
	}
}

// undo books an undo of goods, paid online, of an order of seller-S; commission is that of the sale.
func (f settlementFixture) undo(t *testing.T, orderID, id string, goods, commission, voucher int64) {
	t.Helper()
	b, ok := books.Undo{
		ID: "rpc:" + id, OrderID: orderID, SellerID: "seller-S", Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		Money: goods, Voucher: voucher, Goods: goods, GoodsPaid: 310000, GoodsUndone: goods,
	}.Batch(commission)
	if !ok {
		t.Fatal("nothing to write")
	}
	if _, err := f.st.ledger.Book(b); err != nil {
		t.Fatal(err)
	}
}

func commissionedSale(orderID string) books.Sale {
	return books.Sale{OrderID: orderID, SellerID: "seller-S", Money: 310000, Commission: 14000, RateBps: 500}
}

func (f settlementFixture) commissioned(t *testing.T, orderID string) {
	t.Helper()
	f.pay(t, orderID, 310000, store.PaymentStatusPaid)
	f.credit(t, commissionedSale(orderID))
}

const (
	totalSettlement = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT
	totalCommission = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION
	totalReversal   = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL
	totalRefund     = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION
	totalVoucher    = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK
	totalXu         = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_XU_CLAWBACK
	totalPaidBack   = paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMPENSATION
)

type totals map[paymentv1.WalletTransactionType]int64

func wantFigures(t *testing.T, got *paymentv1.GetOrderStatementResponse, want totals, net int64, bps int32) {
	t.Helper()
	have := totals{}
	for _, total := range got.GetTotals() {
		have[total.GetType()] = total.GetAmount()
	}
	if len(have) != len(got.GetTotals()) || !maps.Equal(have, want) || got.GetNet() != net || got.GetCommissionRateBps() != bps {
		t.Fatalf("statement = %v, want totals %v net %d bps %d", got, want, net, bps)
	}
}

func TestAStatementHasTheFiguresOfASale(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	got := mustStatement(userCtx("seller-S"), t, f, "order-S")
	if got.GetOrderId() != "order-S" {
		t.Fatalf("order id %q", got.GetOrderId())
	}
	wantFigures(t, got, totals{totalSettlement: 310000, totalCommission: -14000}, 296000, 500)
}

func TestAStatementHasTheFiguresOfAPartialRefund(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	f.undo(t, "order-S", "R1", 124000, 14000, 0)
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-S"),
		totals{totalSettlement: 310000, totalCommission: -14000, totalReversal: 5600, totalRefund: -124000}, 177600, 500)
}

func TestAStatementWithoutACommissionHasNoLineForIt(t *testing.T) {
	f := newSettlementFixture(t)
	f.pay(t, "order-N", 320000, store.PaymentStatusPaid)
	f.credit(t, books.Sale{OrderID: "order-N", SellerID: "seller-S", Money: 320000})
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-N"), totals{totalSettlement: 320000}, 320000, 0)
}

func TestReadingAStatementWritesNothing(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	f.undo(t, "order-S", "R1", 124000, 14000, 0)
	ctx := userCtx("seller-S")
	count := func() (int64, int) {
		_, total, err := f.st.ledger.ListEntries(context.Background(), "seller-S", 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		bal, err := f.st.ledger.Balance(context.Background(), "seller-S")
		if err != nil {
			t.Fatal(err)
		}
		return bal, int(total)
	}
	balBefore, nBefore := count()
	for i := 0; i < 10; i++ {
		if got := mustStatement(ctx, t, f, "order-S"); got.GetNet() != 177600 {
			t.Fatalf("read %d: net %d, want 177600", i, got.GetNet())
		}
	}
	if bal, n := count(); bal != balBefore || n != nBefore {
		t.Fatalf("ledger changed by reads: balance %d->%d entries %d->%d", balBefore, bal, nBefore, n)
	}
}

func TestAStatementKeepsTheRateOfItsSale(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	changed := commissionedSale("order-S")
	changed.Commission, changed.RateBps = 28000, 1000
	if err := f.sale(t, changed); !errors.Is(err, books.ErrBatchConflict) {
		t.Fatalf("a second sale at another rate: %v", err)
	}
	f.undo(t, "order-S", "R1", 310000, 14000, 0)
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-S"),
		totals{totalSettlement: 310000, totalCommission: -14000, totalReversal: 14000, totalRefund: -310000}, 0, 500)
}

func (f settlementFixture) voucherSale(t *testing.T, orderID string) {
	t.Helper()
	f.pay(t, orderID, 320000, store.PaymentStatusPaid)
	f.credit(t, books.Sale{OrderID: orderID, SellerID: "seller-S", Money: 320000, Voucher: 10000})
}

func TestAStatementOfARefundedVoucherOrderEndsAtZero(t *testing.T) {
	f := newSettlementFixture(t)
	f.voucherSale(t, "order-V")
	f.undo(t, "order-V", "R1", 320000, 0, 10000)
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-V"),
		totals{totalSettlement: 330000, totalRefund: -320000, totalVoucher: -10000}, 0, 0)
}

func (f settlementFixture) xuSale(t *testing.T) {
	t.Helper()
	if _, err := f.st.payments.CreateTransaction(context.Background(), store.PaymentTransaction{
		OrderID: "order-X", BuyerID: "buyer-S", Amount: 60000, XuAmount: 40000, Status: store.PaymentStatusPaid,
	}); err != nil {
		t.Fatal(err)
	}
	f.credit(t, books.Sale{OrderID: "order-X", SellerID: "seller-S", Money: 60000, Xu: 40000, Commission: 5000, RateBps: 500})
}

func TestAStatementNamesTheXuPart(t *testing.T) {
	f := newSettlementFixture(t)
	f.xuSale(t)
	got := mustStatement(userCtx("seller-S"), t, f, "order-X")
	wantFigures(t, got, totals{totalSettlement: 100000, totalCommission: -5000}, 95000, 500)
	if got.GetXuCredited() != 40000 {
		t.Errorf("xu_credited = %d, want 40000", got.GetXuCredited())
	}
}

func TestAStatementNamesTheXuTakenBack(t *testing.T) {
	f := newSettlementFixture(t)
	f.xuSale(t)
	b, ok := books.Undo{
		ID: "rpc:R1", OrderID: "order-X", SellerID: "seller-S", Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		Money: 30000, Xu: 20000, Goods: 50000, GoodsPaid: 100000, GoodsUndone: 50000,
	}.Batch(5000)
	if !ok {
		t.Fatal("nothing to write")
	}
	if _, err := f.st.ledger.Book(b); err != nil {
		t.Fatal(err)
	}
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-X"), totals{
		totalSettlement: 100000, totalCommission: -5000, totalReversal: 2500, totalRefund: -30000, totalXu: -20000,
	}, 47500, 500)
}

func TestAStatementNamesTheCompensation(t *testing.T) {
	f := newSettlementFixture(t)
	f.pay(t, "order-W", 392000, store.PaymentStatusPaid)
	f.credit(t, books.Sale{OrderID: "order-W", SellerID: "seller-S", Money: 392000, Xu: 37000, Voucher: 50000, Commission: 22350, RateBps: 500})
	u := books.Undo{
		ID: "rpc:g", OrderID: "order-W", SellerID: "seller-S", Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA,
		Money:   18276, Xu: 1724, Voucher: 2518, Goods: 20000, GoodsPaid: 397000, GoodsUndone: 20000,
	}
	undo, ok := u.Batch(22350)
	comp, compOK := u.Compensation(21393)
	if !ok || !compOK {
		t.Fatal("nothing to write")
	}
	for _, b := range []books.Batch{undo, comp} {
		if _, err := f.st.ledger.Book(b); err != nil {
			t.Fatal(err)
		}
	}
	wantFigures(t, mustStatement(userCtx("seller-S"), t, f, "order-W"), totals{
		totalSettlement: 479000, totalCommission: -22350, totalReversal: 1125, totalRefund: -18276,
		totalVoucher: -2518, totalXu: -1724, totalPaidBack: 21393,
	}, 456650, 500)
}
