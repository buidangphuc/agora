package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type entrylessWallets struct{ store.WalletRepository }

func (entrylessWallets) ResolvePayoutTx(context.Context, string, store.PayoutDecision) (store.PayoutResolution, error) {
	return store.PayoutResolution{}, store.ErrPayoutEntryMissing
}

func (entrylessWallets) GetPayoutRequest(context.Context, string) (store.PayoutRequest, error) {
	return store.PayoutRequest{ID: "p1", SellerID: "seller-1", Status: store.PayoutStatusPending}, nil
}

func wantStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	if s := status.Convert(err); s.Code() != code || s.Message() != message {
		t.Fatalf("got %v %q, want %v %q", s.Code(), s.Message(), code, message)
	}
}

func TestAPayoutKeyReusedWithAnotherAmountIsAConflict(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-1", 500, true)
	first := bankReq("seller-1", 100)
	first.IdempotencyKey = "k-1"
	if _, err := f.h.RequestPayout(sellerCtx("seller-1"), first); err != nil {
		t.Fatal(err)
	}
	second := bankReq("seller-1", 200)
	second.IdempotencyKey = "k-1"
	_, err := f.h.RequestPayout(sellerCtx("seller-1"), second)
	wantStatus(t, err, codes.AlreadyExists, "idempotency_key was already used with a different amount")
	if n := len(f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)); n != 1 {
		t.Fatalf("%d payouts stored, want 1", n)
	}
}

func TestAPaymentThatCannotBePaidSaysWhy(t *testing.T) {
	const refunded = "payment has been refunded; it cannot be paid again"
	cases := map[string]struct {
		status  store.PaymentStatus
		message string
	}{
		"refunded":                     {store.PaymentStatusRefunded, refunded},
		"partially refunded":           {store.PaymentStatusPartiallyRefunded, refunded},
		"pending with a shipped order": {store.PaymentStatusPending, "order is not awaiting payment"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			st := newStores()
			orders := &mockOrderClient{orders: map[string]*orderv1.Order{
				"order-1": {Id: "order-1", BuyerId: "buyer-1", Status: orderv1.OrderStatus_ORDER_STATUS_SHIPPED},
			}}
			h := newHandler(t, st.service(t, orders), permissiveAudit)
			tx := st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 1000, Status: tc.status})
			_, err := h.ProcessMockPayment(userCtx("buyer-1"), &paymentv1.ProcessMockPaymentRequest{TransactionId: tx.ID, SimulateSuccess: true})
			wantStatus(t, err, codes.FailedPrecondition, tc.message)
		})
	}
}

func TestRejectingAPayoutWithoutItsLedgerEntrySaysSo(t *testing.T) {
	st := newStores()
	h := st.handlerWith(t, storeOverrides{wallets: entrylessWallets{st.wallets}})
	_, err := h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: "p1", Outcome: rejected, RejectReason: paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER})
	wantStatus(t, err, codes.FailedPrecondition, "payout has no pending ledger entry")
}

func TestAnUnreachableOrderServiceIsUnavailableToTheSeller(t *testing.T) {
	st := newStores()
	h := newHandler(t, st.service(t, failingOrderClient{}), permissiveAudit)
	tx := st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 1000, Status: store.PaymentStatusPaid})

	_, err := h.GetPayment(userCtx("seller-1"), &paymentv1.GetPaymentRequest{Id: tx.ID})
	wantStatus(t, err, codes.Unavailable, "order service unavailable")

	stored, err := st.payments.GetTransaction(t.Context(), tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.RefundedAmount != 0 || stored.Status != store.PaymentStatusPaid {
		t.Fatalf("stored payment %+v, want PAID with nothing refunded", stored)
	}
}

func TestARefusedCorrectionSaysOnlyWhatWentWrong(t *testing.T) {
	for message, c := range map[string]struct {
		cause error
		code  codes.Code
	}{
		"the key was used for another correction":                                 {store.ErrAdjustmentKeyTaken, codes.AlreadyExists},
		"no such seller, or no such batch or confirmed item of this seller":       {store.ErrAdjustmentTarget, codes.FailedPrecondition},
		"the target was corrected before, or its order since the last comparison": {store.ErrAdjustmentAlreadyMade, codes.FailedPrecondition},
		"another item of the order is open":                                       {store.ErrAdjustmentOtherItemOpen, codes.FailedPrecondition},
		"the booking is missing, send its event again":                            {store.ErrAdjustmentBookingMissing, codes.FailedPrecondition},
		"the seller has an open payout":                                           {store.ErrAdjustmentPayoutOpen, codes.FailedPrecondition},
		"the balance is not the expected one":                                     {store.ErrAdjustmentBalanceChanged, codes.FailedPrecondition},
		"the write-off is above the debt":                                         {store.ErrAdjustmentAboveDebt, codes.FailedPrecondition},
		"the account of the seller is erased":                                     {store.ErrAdjustmentSellerErased, codes.FailedPrecondition},
	} {
		wantStatus(t, refusedCorrection(t, c.cause), c.code, message)
	}
}
