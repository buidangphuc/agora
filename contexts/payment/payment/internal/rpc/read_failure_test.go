package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var errUnreadable = errors.New(leakSecret)

type unreadableLedger struct{ store.LedgerRepository }

func (unreadableLedger) Balance(context.Context, string) (int64, error) { return 0, errUnreadable }

func (unreadableLedger) ListEntries(context.Context, string, int, int) ([]store.LedgerEntry, int64, error) {
	return nil, 0, errUnreadable
}

func (unreadableLedger) SellerFunds(context.Context, []string) (map[string]store.Withdrawal, error) {
	return nil, errUnreadable
}

type unreadableWallets struct{ store.WalletRepository }

func (unreadableWallets) ListPayoutRequestsBySellerID(context.Context, string) ([]store.PayoutRequest, error) {
	return nil, errUnreadable
}

type unreadableRefunds struct{ store.SettlementLedger }

func (unreadableRefunds) ListRefunds(context.Context, string) ([]store.Refund, error) {
	return nil, errUnreadable
}

func TestAnUnreadableStoreIsAnErrorAndNeverAnEmptyAnswer(t *testing.T) {
	seller := sellerCtx("seller-1")
	cases := map[string]struct {
		fail func(*stores) storeOverrides
		read func(*rpc.Handler) (proto.Message, error)
	}{
		"seller wallet": {
			func(s *stores) storeOverrides { return storeOverrides{ledger: unreadableLedger{s.ledger}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.GetSellerWallet(seller, &paymentv1.GetSellerWalletRequest{})
			},
		},
		"wallet balance": {
			func(s *stores) storeOverrides { return storeOverrides{ledger: unreadableLedger{s.ledger}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.GetWalletBalance(seller, &paymentv1.GetWalletBalanceRequest{})
			},
		},
		"ledger entries": {
			func(s *stores) storeOverrides { return storeOverrides{ledger: unreadableLedger{s.ledger}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.ListLedgerEntries(seller, &paymentv1.ListLedgerEntriesRequest{})
			},
		},
		"payout queue": {
			func(s *stores) storeOverrides { return storeOverrides{ledger: unreadableLedger{s.ledger}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.ListPayouts(adminCtx(), &paymentv1.ListPayoutsRequest{Status: paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING})
			},
		},
		"payout history": {
			func(s *stores) storeOverrides { return storeOverrides{wallets: unreadableWallets{s.wallets}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.ListPayoutHistory(seller, &paymentv1.ListPayoutHistoryRequest{})
			},
		},
		"payment with its refunds": {
			func(s *stores) storeOverrides { return storeOverrides{settlement: unreadableRefunds{s.settlement}} },
			func(h *rpc.Handler) (proto.Message, error) {
				return h.GetPayment(userCtx("buyer-1"), &paymentv1.GetPaymentRequest{OrderId: "order-1"})
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			st := newStores()
			st.store(t, store.PaymentTransaction{OrderID: "order-1", BuyerID: "buyer-1", Amount: 1000, Status: store.PaymentStatusPaid})
			credit := store.LedgerEntry{SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement, Amount: 100, Status: store.LedgerStatusCompleted}
			if _, err := st.ledger.AppendReleased(t.Context(), credit); err != nil {
				t.Fatal(err)
			}
			healthy := st.handlerWith(t, storeOverrides{})
			if _, err := healthy.RequestPayout(seller, bankReq("seller-1", 100)); err != nil {
				t.Fatal(err)
			}
			if res, err := tc.read(healthy); err != nil || !res.ProtoReflect().IsValid() {
				t.Fatalf("healthy stores: %v, %v", res, err)
			}

			res, err := tc.read(st.handlerWith(t, tc.fail(st)))
			if status.Code(err) != codes.Internal || res.ProtoReflect().IsValid() {
				t.Fatalf("got %v, %v, want Internal and no response", res, err)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Fatal("driver text reached the caller")
			}
		})
	}
}

func (unreadableLedger) PayoutFunds(context.Context, []store.PayoutRef) ([]store.Withdrawal, error) {
	return nil, errUnreadable
}
