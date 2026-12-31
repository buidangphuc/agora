package payment_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

type heldPayout struct {
	svc     *payment.Service
	ledger  *fake.InMemoryLedgerRepository
	wallets *fake.InMemoryWalletRepository
	settle  *fake.InMemorySettlementLedger
	seq     int
	id      string
}

func (h *heldPayout) book(t *testing.T, amount int64) string {
	t.Helper()
	h.seq++
	order := fmt.Sprintf("o-%d", h.seq)
	batch := storetest.Sale(order, "s1", amount)
	if amount < 0 {
		batch = books.Batch{
			ID: "undo:" + order, Kind: books.KindUndo, SellerID: "s1", OrderID: order, ReferenceID: order,
			Lines: []books.Line{{Account: books.Seller, Amount: amount}, {Account: books.BuyerMoney, Amount: -amount}},
		}
	}
	if _, err := h.ledger.Book(batch); err != nil {
		t.Fatal(err)
	}
	return order
}

func (h *heldPayout) release(t *testing.T, order string) {
	t.Helper()
	if err := h.settle.ReleaseOrder(context.Background(), order, "s1", time.Now()); err != nil {
		t.Fatal(err)
	}
}

func newHeldPayout(t *testing.T) *heldPayout {
	t.Helper()
	h := &heldPayout{ledger: fake.NewInMemoryLedgerRepository()}
	h.wallets = fake.NewInMemoryWalletRepository(h.ledger)
	h.settle = fake.NewInMemorySettlementLedger(fake.NewInMemoryPaymentRepository(), h.ledger)
	h.svc = newSvc(nil, h.wallets, nil, nil, withLedger(h.ledger), withSettlement(h.settle))
	h.release(t, h.book(t, 100))
	p, err := h.svc.RequestPayout(context.Background(), "s1", 100, "VCB", "0123456789", "NGUYEN VAN A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	h.id = p.ID
	return h
}

func (h *heldPayout) resolve(outcome store.PayoutStatus) (store.PayoutResolution, error) {
	return h.svc.ResolvePayout(context.Background(), h.id, outcome, "reviewed", "fp", false)
}

func TestCompletingAPayoutCountsOnlyTheReleasedMoney(t *testing.T) {
	for name, released := range map[string]bool{"a held sale does not cover": false, "a released sale covers": true} {
		t.Run(name, func(t *testing.T) {
			h := newHeldPayout(t)
			h.book(t, -100)
			sale := h.book(t, 200)
			if released {
				h.release(t, sale)
			}

			_, err := h.resolve(store.PayoutStatusCompleted)
			want := store.PayoutStatusCompleted
			if !released {
				want = store.PayoutStatusPending
			}
			if errors.Is(err, payment.ErrSellerBalanceShort) == released || (err != nil) == released {
				t.Fatalf("COMPLETED: %v, released = %v", err, released)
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
	h := newHeldPayout(t)
	h.book(t, -100)
	h.book(t, 200)
	if _, err := h.resolve(store.PayoutStatusRejected); err != nil {
		t.Fatal(err)
	}
	if got, err := h.ledger.Balance(context.Background(), "s1"); err != nil || got != 200 {
		t.Fatalf("balance %d, %v, want 200 with the payout returned", got, err)
	}
}

func TestARepeatedCompletionIsNotCheckedAgainstTheBalance(t *testing.T) {
	h := newHeldPayout(t)
	if _, err := h.resolve(store.PayoutStatusCompleted); err != nil {
		t.Fatal(err)
	}
	h.book(t, -100)
	got, err := h.resolve(store.PayoutStatusCompleted)
	if err != nil || !got.AlreadyResolved {
		t.Fatalf("repeat: %+v, %v, want already resolved", got, err)
	}
}
