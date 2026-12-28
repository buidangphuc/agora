package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func setupLedgerHandler(t *testing.T) (*rpc.Handler, *fake.InMemoryLedgerRepository) {
	t.Helper()
	st := newStores()
	return newHandler(t, st.service(t, nil), permissiveAudit), st.ledger
}

func authCtx(id string) context.Context {
	return principalCtx(id, auth.TypeUser, "payment:read", "payment:write", "listing.write")
}

func TestPaymentHandler_WalletLedger(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	ctx := authCtx("seller-1")

	// Seed a credit directly via the repo, then defaulting seller_id to the principal.
	if _, err := ledger.AppendReleased(ctx, store.LedgerEntry{
		SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement,
		Amount: 1000000, Status: store.LedgerStatusCompleted,
	}); err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	// GetWalletBalance defaults to the principal's own id.
	balResp, err := h.GetWalletBalance(ctx, &paymentv1.GetWalletBalanceRequest{})
	if err != nil {
		t.Fatalf("GetWalletBalance failed: %v", err)
	}
	if balResp.GetBalance() != 1000000 {
		t.Errorf("want balance 1000000, got %d", balResp.GetBalance())
	}

	// RequestPayout books a PENDING debit.
	if _, err := h.RequestPayout(ctx, bankReq("", 250000)); err != nil {
		t.Fatalf("RequestPayout failed: %v", err)
	}

	// ListLedgerEntries returns both entries with a total.
	listResp, err := h.ListLedgerEntries(ctx, &paymentv1.ListLedgerEntriesRequest{
		Page: &commonv1.PageRequest{PageSize: 10},
	})
	if err != nil {
		t.Fatalf("ListLedgerEntries failed: %v", err)
	}
	if listResp.GetPage().GetTotal() != 2 {
		t.Errorf("want total 2, got %d", listResp.GetPage().GetTotal())
	}
	if len(listResp.GetEntries()) != 2 {
		t.Fatalf("want 2 entries, got %d", len(listResp.GetEntries()))
	}
	if e := listResp.GetEntries()[0]; e.GetEntryType() != paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT || e.GetEntryStatus() != paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_PENDING || e.GetAmount() != -250000 {
		t.Errorf("newest entry = %v, want a PENDING PAYOUT of -250000", e)
	}
}

func TestPaymentHandler_WalletLedger_AnonymousRejected(t *testing.T) {
	h, _ := setupLedgerHandler(t)

	// No principal in context => Unauthenticated, no panic.
	_, err := h.GetWalletBalance(context.Background(), &paymentv1.GetWalletBalanceRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated, got %v", err)
	}

	_, err = h.RequestPayout(context.Background(), bankReq("", 100))
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated for payout, got %v", err)
	}

	_, err = h.ListLedgerEntries(context.Background(), &paymentv1.ListLedgerEntriesRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated for list, got %v", err)
	}
}

func TestPaymentHandler_WalletLedger_CrossSellerIsolation(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	ctx := authCtx("seller-1")

	_, _ = ledger.AppendReleased(ctx, store.LedgerEntry{SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement, Amount: 100, Status: store.LedgerStatusCompleted})
	_, _ = ledger.AppendReleased(ctx, store.LedgerEntry{SellerID: "seller-2", Type: store.LedgerTypeOrderSettlement, Amount: 999, Status: store.LedgerStatusCompleted})

	// Explicit seller_id scopes the query; seller-1 never sees seller-2's entries.
	resp, err := h.ListLedgerEntries(ctx, &paymentv1.ListLedgerEntriesRequest{
		SellerId: "seller-1",
		Page:     &commonv1.PageRequest{PageSize: 10},
	})
	if err != nil {
		t.Fatalf("ListLedgerEntries failed: %v", err)
	}
	if resp.GetPage().GetTotal() != 1 {
		t.Errorf("want total 1 for seller-1, got %d", resp.GetPage().GetTotal())
	}
	for _, e := range resp.GetEntries() {
		if e.GetSellerId() != "seller-1" {
			t.Errorf("cross-seller leak: %s", e.GetSellerId())
		}
	}
}

func TestEveryStoredLedgerTextHasItsContractValue(t *testing.T) {
	h, ledger := setupLedgerHandler(t)
	types := map[string]paymentv1.WalletTransactionType{
		store.LedgerTypeOrderSettlement:         paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT,
		store.LedgerTypePayout:                  paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT,
		store.LedgerTypeRefundDeduction:         paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION,
		store.LedgerTypeSubscriptionFee:         paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_SUBSCRIPTION_FEE,
		store.LedgerTypeCommission:              paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION,
		store.LedgerTypeCommissionReversal:      paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL,
		store.LedgerTypePlatformVoucherClawback: paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK,
	}
	statuses := map[string]paymentv1.WalletEntryStatus{
		store.LedgerStatusPending:   paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_PENDING,
		store.LedgerStatusCompleted: paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_COMPLETED,
		store.LedgerStatusRejected:  paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_REJECTED,
	}
	for typ, wantType := range types {
		for st, wantStatus := range statuses {
			seller := "seller-" + typ + st
			if _, err := ledger.AppendEntry(t.Context(), store.LedgerEntry{SellerID: seller, Type: typ, Amount: 1, Status: st}); err != nil {
				t.Fatal(err)
			}
			res, err := h.ListLedgerEntries(authCtx(seller), &paymentv1.ListLedgerEntriesRequest{})
			if err != nil || len(res.GetEntries()) != 1 {
				t.Fatalf("%s %s: %v, %v", typ, st, res, err)
			}
			if e := res.GetEntries()[0]; e.GetEntryType() != wantType || e.GetEntryStatus() != wantStatus {
				t.Errorf("%s %s is sent as %s %s", typ, st, e.GetEntryType(), e.GetEntryStatus())
			}
		}
	}
}

func TestAnUnknownLedgerTextIsAnErrorNotAnEntry(t *testing.T) {
	for _, bad := range []store.LedgerEntry{
		{Type: "BONUS", Status: store.LedgerStatusCompleted},
		{Type: store.LedgerTypePayout, Status: "DONE"},
	} {
		h, ledger := setupLedgerHandler(t)
		bad.SellerID, bad.Amount = "seller-1", -1
		if _, err := ledger.AppendEntry(t.Context(), bad); err != nil {
			t.Fatal(err)
		}
		if res, err := h.ListLedgerEntries(authCtx("seller-1"), &paymentv1.ListLedgerEntriesRequest{}); status.Code(err) != codes.Internal {
			t.Errorf("%s %s: %v, %v, want Internal", bad.Type, bad.Status, res, err)
		}
	}
}

func TestListLedgerEntriesReportsClawbackType(t *testing.T) {
	f := newSettlementFixture(t)
	tx := f.voucherSale(t, "order-V")
	f.refund(t, tx.ID, "R1", 128000)
	resp, err := f.h.ListLedgerEntries(userCtx("seller-S"), &paymentv1.ListLedgerEntriesRequest{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var claws []*paymentv1.WalletEntry
	for _, e := range resp.GetEntries() {
		if e.GetEntryType() == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK {
			claws = append(claws, e)
		}
	}
	if len(claws) != 1 || claws[0].GetAmount() != -4000 || claws[0].GetReferenceId() != "R1" {
		t.Fatalf("clawback entries %v, want one of -4000 ref R1", claws)
	}
}

func TestListLedgerEntriesOtherSellerDenied(t *testing.T) {
	f := newSettlementFixture(t)
	tx := f.voucherSale(t, "order-V")
	f.refund(t, tx.ID, "R1", 128000)
	_, err := f.h.ListLedgerEntries(userCtx("seller-X"), &paymentv1.ListLedgerEntriesRequest{SellerId: "seller-S"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
}
