package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func factsOf(err error) map[string]string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetMetadata()
		}
	}
	return nil
}

func TestAWrongAccountIsRefusedWithItsCause(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	short := bankReq("seller-a", 10)
	short.AccountNumber = "12345"
	_, err := f.h.RequestPayout(sellerCtx("seller-a"), short)
	wantRefusal(t, "5 digits", err, codes.InvalidArgument, "PAYOUT_ACCOUNT_NUMBER_INVALID")
	if got := factsOf(err); got["min_digits"] != "6" || got["max_digits"] != "19" {
		t.Errorf("facts = %v", got)
	}
	blank := bankReq("seller-a", 10)
	blank.AccountName = "Søren"
	_, err = f.h.RequestPayout(sellerCtx("seller-a"), blank)
	wantRefusal(t, "a letter that stays", err, codes.InvalidArgument, "PAYOUT_ACCOUNT_NAME_INVALID")

	spelled := bankReq("seller-a", 10)
	spelled.AccountName = " Nguyễn  Văn An "
	res, err := f.h.RequestPayout(sellerCtx("seller-a"), spelled)
	if err != nil || res.GetPayout().GetAccountName() != "NGUYEN VAN AN" {
		t.Fatalf("%v, %v", res, err)
	}
}

func TestTheLastAccountIsOfferedMaskedAndCanBeUsedAgain(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	f.credit(t, "seller-b", 500, true)
	wallet := func(ctx context.Context) *paymentv1.PayoutAccount {
		res, err := f.h.GetSellerWallet(ctx, &paymentv1.GetSellerWalletRequest{SellerId: "seller-a"})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetLastAccount()
	}
	if got := wallet(sellerCtx("seller-a")); got != nil {
		t.Fatalf("account before a payout = %v", got)
	}
	req := bankReq("seller-a", 10)
	req.AccountNumber = "0123456789"
	first, err := f.h.RequestPayout(sellerCtx("seller-a"), req)
	if err != nil {
		t.Fatal(err)
	}
	id := first.GetPayout().GetId()
	got := wallet(sellerCtx("seller-a"))
	if got.GetPayoutId() != id || got.GetAccountNumber() != "******6789" || got.GetAccountName() != "A" || got.GetBankCode() != "VCB" {
		t.Fatalf("account = %v", got)
	}
	if got := wallet(principalCtx("root", auth.TypeUser, staffperm.WalletView)); got != nil {
		t.Errorf("staff read %v", got)
	}

	again, err := f.h.RequestPayout(sellerCtx("seller-a"), &paymentv1.RequestPayoutRequest{
		SellerId: "seller-a", Amount: 20, IdempotencyKey: nextPayoutKey(), AccountOfPayoutId: id,
	})
	if err != nil || again.GetPayout().GetAccountNumber() != "0123456789" || again.GetPayout().GetBankCode() != "VCB" {
		t.Fatalf("%v, %v", again, err)
	}
	_, err = f.h.RequestPayout(sellerCtx("seller-b"), &paymentv1.RequestPayoutRequest{
		SellerId: "seller-b", Amount: 20, IdempotencyKey: nextPayoutKey(), AccountOfPayoutId: id,
	})
	wantCode(t, "the account of another seller", err, codes.NotFound)
	both := bankReq("seller-a", 20)
	both.AccountOfPayoutId = id
	_, err = f.h.RequestPayout(sellerCtx("seller-a"), both)
	wantCode(t, "both", err, codes.InvalidArgument)
}

func TestARefusedOrFailedPayoutDoesNotOfferItsAccount(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	res, err := f.h.RequestPayout(sellerCtx("seller-a"), bankReq("seller-a", 10))
	if err != nil {
		t.Fatal(err)
	}
	f.must(t, res.GetPayout().GetId(), rejected)
	got, err := f.h.GetSellerWallet(sellerCtx("seller-a"), &paymentv1.GetSellerWalletRequest{SellerId: "seller-a"})
	if err != nil || got.GetLastAccount() != nil {
		t.Fatalf("%v, %v", got, err)
	}
}

func TestAShortWalletSaysHowMuchThereIs(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	_, err := f.h.RequestPayout(sellerCtx("seller-a"), bankReq("seller-a", 501))
	wantRefusal(t, "above the balance", err, codes.FailedPrecondition, "INSUFFICIENT_BALANCE")
	if got := factsOf(err)["balance"]; got != "500" {
		t.Errorf("balance = %q", got)
	}
}

func TestHeldMoneySaysWhatCanBeWithdrawn(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	f.credit(t, "seller-a", 300, false)
	_, err := f.h.RequestPayout(sellerCtx("seller-a"), bankReq("seller-a", 600))
	wantRefusal(t, "above the withdrawable amount", err, codes.FailedPrecondition, "FUNDS_ON_HOLD")
	if got := factsOf(err)["withdrawable"]; got != "500" {
		t.Errorf("withdrawable = %q", got)
	}
}

func TestARefundPaidByHandNamesItsCause(t *testing.T) {
	admin := principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide)
	var events []auditx.Event
	h, st := refundHandler(t, writerFunc(func(_ context.Context, ev auditx.Event) error {
		events = append(events, ev)
		return nil
	}))
	byHand := func(reason paymentv1.RefundByHandReason, note string) *paymentv1.ResolveProviderRefundRequest {
		return &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: paidByHand, Reason: reason, Note: note, BankReference: "ft 1"}
	}
	for what, req := range map[string]*paymentv1.ResolveProviderRefundRequest{
		"no reason":             byHand(paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_UNSPECIFIED, "x"),
		"unknown reason":        byHand(99, "x"),
		"other without a note":  byHand(paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER, " "),
		"a retry with a reason": {Id: longRefundID, Resolution: retryRefund, Reason: paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER},
	} {
		_, err := h.ResolveProviderRefund(admin, req)
		wantCode(t, what, err, codes.InvalidArgument)
	}
	res, err := h.ResolveProviderRefund(admin, byHand(paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_ACCOUNT_CLOSED, ""))
	if err != nil || res.GetRefund().GetByHandReason() != paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_ACCOUNT_CLOSED || res.GetRefund().GetBankReference() != "FT1" {
		t.Fatalf("%v, %v", res, err)
	}
	if len(events) != 1 || events[0].Metadata["reason"] != "account_closed" {
		t.Fatalf("audit events %+v", events)
	}

	st.attempts.PutProviderRefund(store.ProviderRefund{ID: "second", Provider: "mock", ProviderTxnID: "T2", Amount: 1, Status: store.ProviderRefundFailed})
	again := byHand(paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_PROVIDER_OUTAGE, "")
	again.Id, again.BankReference = "second", "F T1"
	_, err = h.ResolveProviderRefund(admin, again)
	wantRefusal(t, "a used reference", err, codes.AlreadyExists, "BANK_REFERENCE_TAKEN")
}

func TestAPayoutWithAnEmptiedAccountCanOnlyBeRejected(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-a", 500, true)
	emptied, err := f.st.wallets.RequestPayoutTx(context.Background(), store.PayoutRequest{
		SellerID: "seller-a", Amount: 10, BankCode: "VCB", IdempotencyKey: nextPayoutKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := f.search(t, &paymentv1.ListPayoutsRequest{Status: pendingStatus})
	if len(rows) != 1 || rows[0].GetCanApprove() {
		t.Fatalf("queue = %v", rows)
	}
	_, err = f.resolve(emptied.ID, approved)
	wantRefusal(t, "approve an empty account", err, codes.FailedPrecondition, "PAYOUT_ACCOUNT_ERASED")
	_, err = f.h.RequestPayout(sellerCtx("seller-a"), &paymentv1.RequestPayoutRequest{
		SellerId: "seller-a", Amount: 10, IdempotencyKey: nextPayoutKey(), AccountOfPayoutId: emptied.ID,
	})
	wantRefusal(t, "name an empty account", err, codes.FailedPrecondition, "PAYOUT_ACCOUNT_ERASED")
	f.must(t, emptied.ID, rejected)
}
