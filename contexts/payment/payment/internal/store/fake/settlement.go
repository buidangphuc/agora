package fake

import (
	"context"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// InMemorySettlementLedger is the in-memory store.SettlementLedger over the in-memory payment
// and ledger stores. One mutex plays the payment-row lock; the ledger's own mutex plays
// the seller lock (lock order: s.mu, ledger.mu, payments.mu).
type InMemorySettlementLedger struct {
	mu       sync.Mutex
	payments *InMemoryPaymentRepository
	ledger   *InMemoryLedgerRepository

	undoIDs   []string
	createdAt map[string]time.Time
	undos     map[string]store.UndoRow
	cashSales map[string]store.CodSale
	transfers map[string]fakeTransfer
	answers   []store.UndoAnswer
}

func NewInMemorySettlementLedger(payments *InMemoryPaymentRepository, ledger *InMemoryLedgerRepository) *InMemorySettlementLedger {
	s := &InMemorySettlementLedger{
		payments: payments, ledger: ledger, createdAt: map[string]time.Time{},
		undos: map[string]store.UndoRow{}, cashSales: map[string]store.CodSale{}, transfers: map[string]fakeTransfer{},
	}
	payments.cancelledUnpaid = s.cancelledUnpaid
	payments.lateArrived, payments.transferMoved = s.lateArrived, s.transferMoved
	return s
}

func settledStatus(st store.PaymentStatus) bool {
	return store.IsSettled(st)
}

func (s *InMemorySettlementLedger) settledLocked(orderID string) (store.PaymentTransaction, bool) {
	s.payments.mu.RLock()
	defer s.payments.mu.RUnlock()
	var best store.PaymentTransaction
	found := false
	for _, t := range s.payments.data {
		if t.OrderID != orderID || !settledStatus(t.Status) {
			continue
		}
		if !found || t.CreatedAt.After(best.CreatedAt) {
			best, found = t, true
		}
	}
	return best, found
}

func (s *InMemorySettlementLedger) SettledTransaction(_ context.Context, orderID string) (store.PaymentTransaction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.settledLocked(orderID)
	if !ok {
		return store.PaymentTransaction{}, store.ErrNotSettled
	}
	return t, nil
}

func (s *InMemorySettlementLedger) ListRefunds(_ context.Context, paymentID string) ([]store.Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Refund
	for _, id := range s.undoIDs {
		r := s.undos[id]
		if r.PaymentID != paymentID || !r.Booked() {
			continue
		}
		var status store.ProviderRefundStatus
		if r.TransferID != "" {
			status = store.ProviderRefundRequested
			if late, ok := s.payments.lateOf(paymentID); ok && late.ID == r.TransferID {
				status = late.status
			}
		}
		out = append(out, store.RefundOf(r, s.createdAt[id], status))
	}
	return out, nil
}

func (s *InMemorySettlementLedger) OrderSettlement(_ context.Context, orderID string) (store.OrderSettlementView, error) {
	s.ledger.mu.RLock()
	defer s.ledger.mu.RUnlock()
	return store.SettlementOf(s.ledger.books.ofOrder(orderID))
}

func (s *InMemorySettlementLedger) ReleaseOrder(_ context.Context, orderID, _ string, _ time.Time) error {
	s.ledger.Release(orderID)
	return nil
}

var _ store.SettlementLedger = (*InMemorySettlementLedger)(nil)
