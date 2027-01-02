package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestAPayoutCarriesTheColumnsOfTheSellersMoney(t *testing.T) {
	pool := migratedPool(t)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	if err := storetest.Released(t.Context(), pool, "o1", "S", 1000); err != nil {
		t.Fatal(err)
	}
	asked, err := repo.RequestPayoutTx(t.Context(), store.PayoutRequest{ID: "p1", SellerID: "S", Amount: 400, BankCode: "VCB", IdempotencyKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if asked.Version != 1 || asked.UpdatedAt.IsZero() {
		t.Errorf("a new payout: version %d updated %v", asked.Version, asked.UpdatedAt)
	}
	stored, err := repo.GetPayoutRequest(t.Context(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != 1 || !stored.UpdatedAt.Equal(asked.UpdatedAt) || stored.TransferCode != "" || stored.Failure != 0 ||
		stored.RejectReason != 0 || stored.Unclaimed || !stored.ApprovedAt.IsZero() || !stored.PaidAt.IsZero() {
		t.Errorf("a new payout reads %+v", stored)
	}

	approved, paid := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC), time.Date(2027, 1, 3, 3, 0, 0, 0, time.UTC)
	mustExec(t, pool, `UPDATE payout_requests SET status = 20, transfer_code = 'AGR0123456789AB', failure = 'returned_by_bank', approved_by = 'fp', approved_at = $1, paid_at = $2, unclaimed = true, version = 7, updated_at = $2
		WHERE id = 'p1'`, approved, paid)
	all, err := repo.ListPayoutRequestsBySellerID(t.Context(), "S")
	if err != nil || len(all) != 1 {
		t.Fatalf("list = %+v, %v", all, err)
	}
	p := all[0]
	if p.TransferCode != "AGR0123456789AB" || p.Failure != paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK ||
		p.RejectReason != 0 || p.ApprovedBy != "fp" ||
		!p.ApprovedAt.Equal(approved) || !p.PaidAt.Equal(paid) || !p.Unclaimed || p.Version != 7 || !p.UpdatedAt.Equal(paid) {
		t.Errorf("the payout reads %+v", p)
	}

	mustExec(t, pool, `UPDATE payout_requests SET status = 4, transfer_code = '', approved_at = NULL, failure = '', reject_reason = 'not_covered' WHERE id = 'p1'`)
	if p, err = repo.GetPayoutRequest(t.Context(), "p1"); err != nil || p.RejectReason != paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_NOT_COVERED {
		t.Errorf("the rejected payout reads %+v, %v", p, err)
	}
}
