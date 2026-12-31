package rpc_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func adminCtx() context.Context {
	return principalCtx("admin-1", auth.TypeUser, financePermissions...)
}

func TestAPaymentListsItsRefundsWithFixedReasons(t *testing.T) {
	f := newLedgerFixture(t, true)
	tx := f.payAndCredit(t)
	seller := userCtx("seller-L")
	for _, r := range []struct {
		id     string
		amount int64
	}{{"R1", 200000}, {"R2", 100000}} {
		if _, err := storetest.Decided(context.Background(), f.svc, tx.GetId(), r.id, r.amount); err != nil {
			t.Fatal(err)
		}
	}

	for name, ctx := range map[string]context.Context{"buyer": userCtx("buyer-L"), "seller": seller, "admin": adminCtx()} {
		res, err := f.h.GetPayment(ctx, &paymentv1.GetPaymentRequest{OrderId: "order-L"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		p := res.GetTransaction()
		if p.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PARTIALLY_REFUNDED || p.GetRefundedAmount() != 300000 || len(p.GetRefunds()) != 2 {
			t.Fatalf("%s: %v", name, p)
		}
		r1, r2 := p.GetRefunds()[0], p.GetRefunds()[1]
		if r1.GetId() != "rpc:R1" || r1.GetSourceId() != "R1" || r1.GetSource() != paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN ||
			r1.GetRequestedAmount() != 200000 || r1.GetAmount() != 200000 || r1.GetReason() != "goodwill" || r1.GetCreatedAt() == nil {
			t.Fatalf("%s: first refund %v", name, r1)
		}
		if r2.GetId() != "rpc:R2" || r2.GetSourceId() != "R2" || r2.GetAmount() != 100000 {
			t.Fatalf("%s: second refund %v", name, r2)
		}
	}
	for name, ctx := range map[string]context.Context{
		"another seller": userCtx("seller-X"),
		"service":        principalCtx("seller-L", auth.TypeService),
	} {
		if _, err := f.h.GetPayment(ctx, &paymentv1.GetPaymentRequest{Id: tx.GetId()}); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("%s: want PermissionDenied, got %v", name, err)
		}
	}
}

func TestARefusedUndoIsNotListedAsARefund(t *testing.T) {
	f := newLedgerFixture(t, true)
	tx := f.payAndCredit(t)
	if _, err := storetest.Decided(context.Background(), f.svc, tx.GetId(), "R1", 600000); err != nil {
		t.Fatal(err)
	}
	res, err := f.h.GetPayment(userCtx("buyer-L"), &paymentv1.GetPaymentRequest{OrderId: "order-L"})
	if err != nil {
		t.Fatal(err)
	}
	if p := res.GetTransaction(); len(p.GetRefunds()) != 0 || p.GetRefundedAmount() != 0 {
		t.Fatalf("payment %v, want no refund", p)
	}
}

type failingOrderClient struct{}

func (failingOrderClient) GetOrder(context.Context, *orderv1.GetOrderRequest, ...grpc.CallOption) (*orderv1.GetOrderResponse, error) {
	return nil, status.Error(codes.Unavailable, "order down")
}

// An order service lookup failure never lets a non-buyer through.
func TestGetPayment_SellerLookupFailureIsNotSuccess(t *testing.T) {
	st := newStores()
	h := newHandler(t, st.service(t, failingOrderClient{}), permissiveAudit)
	tx, err := st.payments.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: "o", BuyerID: "b", Amount: 10, Status: store.PaymentStatusPaid})
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.GetPayment(userCtx("seller-L"), &paymentv1.GetPaymentRequest{Id: tx.ID})
	if code := status.Code(err); code == codes.OK || code == codes.PermissionDenied {
		t.Fatalf("lookup failure: want a NotFound/Internal error, got %v", err)
	}
	if _, err := h.GetPayment(userCtx("b"), &paymentv1.GetPaymentRequest{Id: tx.ID}); err != nil {
		t.Fatalf("the buyer needs no lookup: %v", err)
	}
}

func TestListLedgerEntries_References(t *testing.T) {
	f := newLedgerFixture(t, true)
	tx := f.payAndCredit(t)
	seller := userCtx("seller-L")
	for id, amount := range map[string]int64{"R1": 200000, "R2": 100000} {
		if _, err := storetest.Decided(context.Background(), f.svc, tx.GetId(), id, amount); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.h.ListLedgerEntries(seller, &paymentv1.ListLedgerEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]paymentv1.WalletTransactionType{}
	for _, e := range res.GetEntries() {
		refs[e.GetReferenceId()] = e.GetEntryType()
	}
	want := map[string]paymentv1.WalletTransactionType{
		tx.GetOrderId(): paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT,
		"rpc:R1":        paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION,
		"rpc:R2":        paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION,
	}
	if len(refs) != len(want) {
		t.Fatalf("references %v, want %v", refs, want)
	}
	for k, v := range want {
		if refs[k] != v {
			t.Fatalf("references %v, want %v", refs, want)
		}
	}
}

func TestAnUnpaidCancelListsARefundOnlyForLateMoney(t *testing.T) {
	ctx := context.Background()
	st := newStores()
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{"o1": {
		Id: "o1", BuyerId: "buyer-1", SellerId: "seller-1", TotalAmount: 50000, Currency: "VND", CheckoutId: "c1",
		Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
	}}}
	f := &refundFlow{t: t, svc: st.service(t, orders)}
	f.h = newHandler(t, f.svc, permissiveAudit)
	f.id = startAttempt(t, f.h, "o1").GetAttempt().GetId()
	orders.orders["o1"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
	if _, err := st.settlement.BookUndo(ctx, store.UndoAsked{Undo: store.Undo{Undo: books.Undo{
		ID: "cancel:o1", OrderID: "o1", SellerID: "seller-1", Kind: orderv1.UndoKind_UNDO_KIND_CANCEL,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_NONE, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, OrderValue: 50000,
		Goods: 50000, Money: 50000, GoodsPaid: 50000, GoodsUndone: 50000, AllGoodsUndone: true,
	}, Asked: 50000}}); err != nil {
		t.Fatal(err)
	}
	buyer := principalCtx("buyer-1", auth.TypeUser)
	read := func() *paymentv1.PaymentTransaction {
		res, err := f.h.GetPayment(buyer, &paymentv1.GetPaymentRequest{OrderId: "o1"})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetTransaction()
	}
	if p := read(); p.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_CANCELLED || len(p.GetRefunds()) != 0 {
		t.Fatalf("payment %v, want cancelled without a refund", p)
	}
	f.pay()
	p := read()
	if p.GetRefundedAmount() != 0 || len(p.GetRefunds()) != 1 || p.GetRefunds()[0].GetAmount() != 50000 ||
		p.GetRefunds()[0].GetProviderStatus() != paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_REQUESTED {
		t.Fatalf("payment %v, want one refund of the late money", p)
	}
	f.sweep()
	if got := read().GetRefunds()[0].GetProviderStatus(); got != paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SUCCEEDED {
		t.Fatalf("status %v, want SUCCEEDED", got)
	}
	answers := st.settlement.(*fake.InMemorySettlementLedger).Answers()
	if last := answers[len(answers)-1]; last.Transfer != paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID || last.Late != 50000 || last.Version != 3 {
		t.Fatalf("answers %+v", answers)
	}
}
