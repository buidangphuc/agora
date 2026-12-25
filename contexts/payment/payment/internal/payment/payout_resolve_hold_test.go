package payment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

const resolveHold = 7 * 24 * time.Hour

type heldPayout struct {
	svc     *payment.Service
	ledger  *fake.InMemoryLedgerRepository
	wallets *fake.InMemoryWalletRepository
	now     time.Time
	id      string
}

func (h *heldPayout) book(t *testing.T, typ string, amount int64, age time.Duration) {
	t.Helper()
	if _, err := h.ledger.AppendEntry(context.Background(), store.LedgerEntry{
		SellerID: "s1", Type: typ, Amount: amount, Status: store.LedgerStatusCompleted, CreatedAt: h.now.Add(-age),
	}); err != nil {
		t.Fatal(err)
	}
}

func newHeldPayout(t *testing.T, window time.Duration) *heldPayout {
	t.Helper()
	h := &heldPayout{ledger: fake.NewInMemoryLedgerRepository(), now: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)}
	h.wallets = fake.NewInMemoryWalletRepository(h.ledger)
	h.svc = newSvc(nil, h.wallets, nil, nil, withLedger(h.ledger),
		withOptions(payment.WithPayoutHold(window), payment.WithClock(func() time.Time { return h.now })))
	h.book(t, store.LedgerTypeOrderSettlement, 100, 30*24*time.Hour)
	p, err := h.svc.RequestPayout(context.Background(), "s1", 100, "VCB", "0123456789", "NGUYEN VAN A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	h.id = p.ID
	return h
}

func (h *heldPayout) resolve(outcome store.PayoutStatus) (store.PayoutResolution, error) {
	return h.svc.ResolvePayout(context.Background(), h.id, outcome, "reviewed", "fp")
}

func TestCompletingAPayoutCountsOnlyTheMoneyReleasedAtTheServiceClock(t *testing.T) {
	cases := map[string]struct {
		window  time.Duration
		saleAge time.Duration
		wait    time.Duration
		short   bool
	}{
		"a fresh sale is held":                          {window: resolveHold, saleAge: time.Minute, short: true},
		"a fresh sale is released when the clock moves": {window: resolveHold, saleAge: time.Minute, wait: resolveHold},
		"no hold window":                                {saleAge: time.Minute},
		"a sale exactly as old as the window":           {window: resolveHold, saleAge: resolveHold},
		"a sale one second younger than the window":     {window: resolveHold, saleAge: resolveHold - time.Second, short: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHeldPayout(t, tc.window)
			h.book(t, store.LedgerTypeRefundDeduction, -100, 0)
			h.book(t, store.LedgerTypeOrderSettlement, 200, tc.saleAge)
			h.now = h.now.Add(tc.wait)

			_, err := h.resolve(store.PayoutStatusCompleted)
			want := store.PayoutStatusCompleted
			if tc.short {
				want = store.PayoutStatusPending
			}
			if errors.Is(err, payment.ErrSellerBalanceShort) != tc.short || (err != nil) != tc.short {
				t.Fatalf("COMPLETED: %v, want short = %v", err, tc.short)
			}
			got, err := h.wallets.GetPayoutRequest(context.Background(), h.id)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != want {
				t.Fatalf("payout status %d, want %d", got.Status, want)
			}
		})
	}
}

func TestAShortPayoutCanStillBeRejected(t *testing.T) {
	h := newHeldPayout(t, resolveHold)
	h.book(t, store.LedgerTypeRefundDeduction, -100, 0)
	h.book(t, store.LedgerTypeOrderSettlement, 200, time.Minute)
	if _, err := h.resolve(store.PayoutStatusRejected); err != nil {
		t.Fatal(err)
	}
	if got, err := h.ledger.Balance(context.Background(), "s1"); err != nil || got != 200 {
		t.Fatalf("balance %d, %v, want 200 with the payout returned", got, err)
	}
}

func TestARepeatedCompletionIsNotCheckedAgainstTheBalance(t *testing.T) {
	h := newHeldPayout(t, resolveHold)
	if _, err := h.resolve(store.PayoutStatusCompleted); err != nil {
		t.Fatal(err)
	}
	h.book(t, store.LedgerTypeRefundDeduction, -100, 0)
	got, err := h.resolve(store.PayoutStatusCompleted)
	if err != nil || !got.AlreadyResolved {
		t.Fatalf("repeat: %+v, %v, want already resolved", got, err)
	}
}
