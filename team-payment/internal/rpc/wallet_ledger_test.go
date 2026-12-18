package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	commonv1 "github.com/buidangphuc/team-payment/generated/platform/common/v1"
	paymentv1 "github.com/buidangphuc/team-payment/generated/platform/payment/v1"
	"github.com/buidangphuc/team-payment/internal/rpc"
	"github.com/buidangphuc/team-payment/internal/store"
	"github.com/buidangphuc/team-payment/internal/store/fake"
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
	if _, err := ledger.AppendEntry(ctx, store.LedgerEntry{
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

	// RequestWalletPayout books a PENDING debit.
	payoutResp, err := h.RequestWalletPayout(ctx, &paymentv1.RequestWalletPayoutRequest{Amount: 250000})
	if err != nil {
		t.Fatalf("RequestWalletPayout failed: %v", err)
	}
	if payoutResp.GetEntry().GetStatus() != store.LedgerStatusPending {
		t.Errorf("want PENDING entry, got %s", payoutResp.GetEntry().GetStatus())
	}
	if payoutResp.GetEntry().GetAmount() != -250000 {
		t.Errorf("want debit -250000, got %d", payoutResp.GetEntry().GetAmount())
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
		t.Errorf("want 2 entries, got %d", len(listResp.GetEntries()))
	}
}

func TestPaymentHandler_WalletLedger_AnonymousRejected(t *testing.T) {
	h, _ := setupLedgerHandler(t)

	// No principal in context => Unauthenticated, no panic.
	_, err := h.GetWalletBalance(context.Background(), &paymentv1.GetWalletBalanceRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("want Unauthenticated, got %v", err)
	}

	_, err = h.RequestWalletPayout(context.Background(), &paymentv1.RequestWalletPayoutRequest{Amount: 100})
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

	_, _ = ledger.AppendEntry(ctx, store.LedgerEntry{SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement, Amount: 100, Status: store.LedgerStatusCompleted})
	_, _ = ledger.AppendEntry(ctx, store.LedgerEntry{SellerID: "seller-2", Type: store.LedgerTypeOrderSettlement, Amount: 999, Status: store.LedgerStatusCompleted})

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
		if e.GetType() == "PLATFORM_VOUCHER_CLAWBACK" {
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
