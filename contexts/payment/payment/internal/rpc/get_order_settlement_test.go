package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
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

func getSettlement(ctx context.Context, f settlementFixture, orderID string) (*paymentv1.GetOrderSettlementResponse, error) {
	return f.h.GetOrderSettlement(ctx, &paymentv1.GetOrderSettlementRequest{OrderId: orderID})
}

func wantBreakdown(t *testing.T, got *paymentv1.GetOrderSettlementResponse, credited, commission, reversed, deducted, net int64, bps int32) {
	t.Helper()
	if got.GetCredited() != credited || got.GetCommission() != commission || got.GetCommissionReversed() != reversed ||
		got.GetRefundDeducted() != deducted || got.GetNet() != net || got.GetCommissionRateBps() != bps {
		t.Fatalf("breakdown = %v, want credited %d commission %d reversed %d deducted %d net %d bps %d",
			got, credited, commission, reversed, deducted, net, bps)
	}
}

func TestGetOrderSettlement_SellerReadsTheBreakdownOfASettledOrder(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	got, err := getSettlement(userCtx("seller-S"), f, "order-S")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	if got.GetOrderId() != "order-S" {
		t.Fatalf("order id %q", got.GetOrderId())
	}
	wantBreakdown(t, got, 310000, 14000, 0, 0, 296000, 500)
}

func TestGetOrderSettlement_BreakdownReflectsAPartialRefund(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	f.undo(t, "order-S", "R1", 124000, 14000, 0)
	got, err := getSettlement(userCtx("seller-S"), f, "order-S")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	wantBreakdown(t, got, 310000, 14000, 5600, 124000, 177600, 500)
}

func TestGetOrderSettlement_OrderSettledWithoutCommissionReportsZeroCommission(t *testing.T) {
	f := newSettlementFixture(t)
	f.pay(t, "order-N", 320000, store.PaymentStatusPaid)
	f.credit(t, books.Sale{OrderID: "order-N", SellerID: "seller-S", Money: 320000})
	got, err := getSettlement(userCtx("seller-S"), f, "order-N")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	wantBreakdown(t, got, 320000, 0, 0, 0, 320000, 0)
}

func TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	for name, ctx := range map[string]context.Context{
		"another seller": userCtx("seller-X"),
		"buyer":          userCtx("buyer-S"),
	} {
		_, err := getSettlement(ctx, f, "order-S")
		if status.Code(err) != codes.NotFound {
			t.Fatalf("%s: want NotFound, got %v", name, err)
		}
		_, unknown := getSettlement(ctx, f, "order-unknown")
		if status.Code(unknown) != codes.NotFound || status.Convert(unknown).Message() != status.Convert(err).Message() {
			t.Fatalf("%s: must look the same as an unknown order: %v vs %v", name, err, unknown)
		}
	}
}

func TestGetOrderSettlement_AServiceOrAnUnidentifiedCallerNeverReadsIt(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"service with the seller's id": {principalCtx("seller-S", auth.TypeService), codes.NotFound},
		"service with payment:write":   {principalCtx("svc-ops", auth.TypeService, "payment:write"), codes.NotFound},
		"user without an id":           {userCtx(""), codes.Unauthenticated},
		"anonymous":                    {principalCtx("anonymous", auth.TypeAnonymous), codes.Unauthenticated},
		"no principal":                 {context.Background(), codes.Unauthenticated},
	} {
		got, err := getSettlement(tc.ctx, f, "order-S")
		if status.Code(err) != tc.want || got != nil {
			t.Errorf("%s: %v %v, want %v", name, got, err, tc.want)
		}
		if _, unknown := getSettlement(tc.ctx, f, "order-unknown"); status.Convert(unknown).Message() != status.Convert(err).Message() {
			t.Errorf("%s: must look the same as an unknown order: %v vs %v", name, err, unknown)
		}
	}
}

func TestGetOrderSettlement_AdminCanReadAnySettlement(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	f.undo(t, "order-S", "R1", 124000, 14000, 0)
	want, err := getSettlement(userCtx("seller-S"), f, "order-S")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	got, err := getSettlement(adminCtx(), f, "order-S")
	if err != nil {
		t.Fatalf("admin read: %v", err)
	}
	wantBreakdown(t, got, want.GetCredited(), want.GetCommission(), want.GetCommissionReversed(),
		want.GetRefundDeducted(), want.GetNet(), want.GetCommissionRateBps())
	if got.GetNet() != 177600 {
		t.Fatalf("admin net %d, want 177600", got.GetNet())
	}
}

func TestGetOrderSettlement_UnsettledOrderIsNotFound(t *testing.T) {
	f := newSettlementFixture(t)
	f.pay(t, "order-pending", 100000, store.PaymentStatusPending)
	f.pay(t, "order-void", 100000, store.PaymentStatusPending)
	if _, err := f.st.payments.CancelUnpaid(context.Background(), "order-void"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"order-pending", "order-void"} {
		if _, err := getSettlement(userCtx("seller-S"), f, id); status.Code(err) != codes.NotFound {
			t.Fatalf("%s: want NotFound, got %v", id, err)
		}
	}
}

func TestGetOrderSettlement_MissingOrderIDIsRejected(t *testing.T) {
	f := newSettlementFixture(t)
	if _, err := getSettlement(userCtx("seller-S"), f, ""); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("want InvalidArgument, got %v", err)
	}
}

func TestGetOrderSettlement_ReadingTheSettlementWritesNothing(t *testing.T) {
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
		got, err := getSettlement(ctx, f, "order-S")
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if got.GetNet() != 177600 {
			t.Fatalf("read %d: net %d, want 177600", i, got.GetNet())
		}
	}
	if bal, n := count(); bal != balBefore || n != nBefore {
		t.Fatalf("ledger changed by reads: balance %d->%d entries %d->%d", balBefore, bal, nBefore, n)
	}
}

func TestGetOrderSettlement_RateChangeDoesNotAlterEarlierOrders(t *testing.T) {
	// scenario: A rate change does not alter earlier orders
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	changed := commissionedSale("order-S")
	changed.Commission, changed.RateBps = 28000, 1000
	if err := f.sale(t, changed); !errors.Is(err, books.ErrBatchConflict) {
		t.Fatalf("a second sale at another rate: %v", err)
	}
	f.undo(t, "order-S", "R1", 310000, 14000, 0)
	got, err := getSettlement(userCtx("seller-S"), f, "order-S")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	wantBreakdown(t, got, 310000, 14000, 14000, 310000, 0, 500)
}

func (f settlementFixture) voucherSale(t *testing.T, orderID string) {
	t.Helper()
	f.pay(t, orderID, 320000, store.PaymentStatusPaid)
	f.credit(t, books.Sale{OrderID: orderID, SellerID: "seller-S", Money: 320000, Voucher: 10000})
}

func TestGetOrderSettlement_NetIncludesPlatformVoucherClawback(t *testing.T) {
	f := newSettlementFixture(t)
	f.voucherSale(t, "order-V")
	f.undo(t, "order-V", "R1", 320000, 0, 10000)
	got, err := getSettlement(userCtx("seller-S"), f, "order-V")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	wantBreakdown(t, got, 330000, 0, 0, 320000, 0, 0)
	if got.GetPlatformVoucherClawback() != 10000 {
		t.Fatalf("platform_voucher_clawback = %d, want 10000", got.GetPlatformVoucherClawback())
	}
}

func TestGetOrderSettlement_NoVoucherReportsZeroClawback(t *testing.T) {
	f := newSettlementFixture(t)
	f.commissioned(t, "order-S")
	f.undo(t, "order-S", "R1", 124000, 14000, 0)
	got, err := getSettlement(userCtx("seller-S"), f, "order-S")
	if err != nil {
		t.Fatalf("seller read: %v", err)
	}
	if got.GetPlatformVoucherClawback() != 0 {
		t.Fatalf("platform_voucher_clawback = %d, want 0", got.GetPlatformVoucherClawback())
	}
	wantBreakdown(t, got, 310000, 14000, 5600, 124000, 177600, 500)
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

func TestTheSettlementNamesTheXuPart(t *testing.T) {
	f := newSettlementFixture(t)
	f.xuSale(t)
	got, err := getSettlement(userCtx("seller-S"), f, "order-X")
	if err != nil {
		t.Fatal(err)
	}
	wantBreakdown(t, got, 100000, 5000, 0, 0, 95000, 500)
	if got.GetXuCredited() != 40000 {
		t.Errorf("xu_credited = %d, want 40000", got.GetXuCredited())
	}
}

func TestTheSettlementNamesTheXuTakenBack(t *testing.T) {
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
	got, err := getSettlement(userCtx("seller-S"), f, "order-X")
	if err != nil {
		t.Fatal(err)
	}
	wantBreakdown(t, got, 100000, 5000, 2500, 30000, 47500, 500)
	if got.GetXuClawback() != 20000 {
		t.Errorf("xu_clawback = %d, want 20000", got.GetXuClawback())
	}
}

func TestTheSettlementNamesTheCompensation(t *testing.T) {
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
	got, err := getSettlement(userCtx("seller-S"), f, "order-W")
	if err != nil {
		t.Fatal(err)
	}
	wantBreakdown(t, got, 479000, 22350, 1125, 18276, 456650, 500)
	if got.GetXuClawback() != 1724 || got.GetPlatformVoucherClawback() != 2518 || got.GetCompensation() != 21393 {
		t.Errorf("parts = xu %d voucher %d compensation %d, want 1724, 2518, 21393",
			got.GetXuClawback(), got.GetPlatformVoucherClawback(), got.GetCompensation())
	}
}
