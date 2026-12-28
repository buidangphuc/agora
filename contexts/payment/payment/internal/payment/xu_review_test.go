package payment_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

type incomeLedger struct {
	*fake.InMemoryLedgerRepository
	income map[string]store.XuIncome
	since  time.Time
	calls  int
}

func (l *incomeLedger) XuIncome(_ context.Context, _ []string, since time.Time) (map[string]store.XuIncome, error) {
	l.calls++
	l.since = since
	return l.income, nil
}

func TestAPayoutIsMarkedAtBothLimits(t *testing.T) {
	ledger := &incomeLedger{InMemoryLedgerRepository: fake.NewInMemoryLedgerRepository(), income: map[string]store.XuIncome{
		"both-limits":    {Xu: 1000000, Sales: 3333333},
		"share-too-low":  {Xu: 1000000, Sales: 3333334},
		"income-too-low": {Xu: 999999, Sales: 999999},
		"only-xu":        {Xu: 5000000, Sales: 5000000},
		"no-xu":          {Sales: 5000000},
		"refunded":       {},
	}}
	wallet := fake.NewInMemoryWalletRepository(ledger.InMemoryLedgerRepository)
	svc := newSvc(nil, wallet, nil, nil, withLedger(ledger), withOptions(payment.WithXuReview(30, 1000000)))
	for seller := range ledger.income {
		if _, err := ledger.AppendReleased(t.Context(), store.LedgerEntry{SellerID: seller, Type: store.LedgerTypeOrderSettlement, Amount: 100, Status: store.LedgerStatusCompleted}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RequestPayout(t.Context(), seller, 10, "VCB", "0123456789", "Name", "key-"+seller); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, _, err := svc.ListPayouts(t.Context(), store.PayoutStatusPending, "", 20)
	if err != nil || len(rows) != len(ledger.income) {
		t.Fatalf("%d rows, %v, want %d", len(rows), err, len(ledger.income))
	}
	want := map[string]struct {
		share  int32
		marked bool
	}{"both-limits": {3000, true}, "share-too-low": {2999, false}, "income-too-low": {10000, false}, "only-xu": {10000, true}, "no-xu": {0, false}, "refunded": {0, false}}
	for _, r := range rows {
		w := want[r.Payout.SellerID]
		if r.XuShareBps != w.share || r.NeedsReview != w.marked || r.XuIncome != ledger.income[r.Payout.SellerID].Xu || !r.CanComplete {
			t.Errorf("%s: share %d, marked %v, income %d, can complete %v, want %d and %v", r.Payout.SellerID, r.XuShareBps, r.NeedsReview, r.XuIncome, r.CanComplete, w.share, w.marked)
		}
	}
	if ledger.calls != 1 {
		t.Errorf("%d queries for one page, want 1", ledger.calls)
	}
	if age := time.Since(ledger.since); age < 30*24*time.Hour || age > 30*24*time.Hour+time.Minute {
		t.Errorf("the window starts %v ago, want 30 days", age)
	}
}
