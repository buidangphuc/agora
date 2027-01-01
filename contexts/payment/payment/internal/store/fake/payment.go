package fake

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type InMemoryPaymentRepository struct {
	mu       sync.RWMutex
	settling sync.Mutex
	data     map[string]store.PaymentTransaction

	cancelledUnpaid func(orderID string) bool
	receipts        map[string]int64

	late          map[string]lateMoney
	lateArrived   func(orderID string, u store.Unmatched)
	transferMoved func(id string, status store.ProviderRefundStatus, byHand bool)
	looseMoved    func(store.UnmatchedChange)
}

func NewInMemoryPaymentRepository() *InMemoryPaymentRepository {
	return &InMemoryPaymentRepository{
		data: make(map[string]store.PaymentTransaction),
	}
}

func (r *InMemoryPaymentRepository) CreateTransaction(_ context.Context, t store.PaymentTransaction) (store.PaymentTransaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.Currency == "" {
		t.Currency = "VND"
	}
	if t.Status == 0 {
		t.Status = store.PaymentStatusPending
	}
	t.CreatedAt = time.Now()
	t.UpdatedAt = time.Now()
	if t.Status != store.PaymentStatusCancelled {
		for _, x := range r.data {
			if x.OrderID == t.OrderID && x.Status != store.PaymentStatusCancelled {
				return x, nil
			}
		}
	}
	r.data[t.ID] = t
	return t, nil
}

func (r *InMemoryPaymentRepository) GetTransaction(_ context.Context, id string) (store.PaymentTransaction, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.data[id]
	if !ok {
		return store.PaymentTransaction{}, store.ErrTransactionNotFound
	}
	return t, nil
}

func (r *InMemoryPaymentRepository) GetTransactionByOrderID(_ context.Context, orderID string) (store.PaymentTransaction, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var found store.PaymentTransaction
	ok := false
	for _, t := range r.data {
		if t.OrderID != orderID {
			continue
		}
		if !ok || (found.Status == store.PaymentStatusCancelled && t.Status != store.PaymentStatusCancelled) {
			found, ok = t, true
		}
	}
	if !ok {
		return store.PaymentTransaction{}, store.ErrTransactionNotFound
	}
	return found, nil
}

func (r *InMemoryPaymentRepository) UpdateStatus(_ context.Context, id string, status store.PaymentStatus, providerRef string) (store.PaymentTransaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.data[id]
	if !ok {
		return store.PaymentTransaction{}, store.ErrTransactionNotFound
	}
	t.Status = status
	t.ProviderReference = providerRef
	t.UpdatedAt = time.Now()
	r.data[id] = t
	return t, nil
}

func (r *InMemoryPaymentRepository) UpdateTransactionStatus(_ context.Context, id string, status store.PaymentStatus, providerRef string) (store.PaymentTransaction, error) {
	return r.updateStatusFromSettleable(id, status, providerRef)
}

// updateStatusFromSettleable is the compare-and-set the Postgres writer runs:
// the write applies only to a PENDING or FAILED payment.
func (r *InMemoryPaymentRepository) updateStatusFromSettleable(id string, status store.PaymentStatus, providerRef string) (store.PaymentTransaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.data[id]
	if !ok {
		return store.PaymentTransaction{}, store.ErrTransactionNotFound
	}
	if t.Status != store.PaymentStatusPending && t.Status != store.PaymentStatusFailed {
		return store.PaymentTransaction{}, store.ErrNotSettleable
	}
	t.Status = status
	t.ProviderReference = providerRef
	t.UpdatedAt = time.Now()
	r.data[id] = t
	return t, nil
}

// CancelUnpaid is the in-memory compare-and-set PENDING|FAILED -> CANCELLED.
func (r *InMemoryPaymentRepository) CancelUnpaid(_ context.Context, orderID string) (store.CancelUnpaidOutcome, error) {
	r.settling.Lock()
	defer r.settling.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	outcome := store.CancelAbsent
	for id, t := range r.data {
		if t.OrderID != orderID {
			continue
		}
		switch t.Status {
		case store.PaymentStatusPending, store.PaymentStatusFailed:
			t.Status = store.PaymentStatusCancelled
			t.UpdatedAt = time.Now()
			r.data[id] = t
			outcome = store.CancelVoided
		case store.PaymentStatusCancelled:
			if outcome == store.CancelAbsent {
				outcome = store.CancelAlreadyCancelled
			}
		default:
			if outcome == store.CancelAbsent {
				outcome = store.CancelOtherStatus
			}
		}
	}
	return outcome, nil
}

func (r *InMemoryPaymentRepository) OrderTransactions(orderID string) []store.PaymentTransaction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.PaymentTransaction
	for _, t := range r.data {
		if t.OrderID == orderID {
			out = append(out, t)
		}
	}
	return out
}

// LinkReceipt records that a receipt of amount settled the payment. Test seeding only.
func (r *InMemoryPaymentRepository) LinkReceipt(id, provider, txnID string, amount int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.data[id]
	t.SettledProvider, t.SettledTxnID = provider, txnID
	r.data[id] = t
	if r.receipts == nil {
		r.receipts = map[string]int64{}
	}
	r.receipts[txnID] = amount
}

func (r *InMemoryPaymentRepository) received(txnID string) (int64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	amount, ok := r.receipts[txnID]
	return amount, ok
}

type lateMoney struct {
	store.LateTransfer
	status store.ProviderRefundStatus
}

func (r *InMemoryPaymentRepository) arrivedLate(orderID string, u store.Unmatched) {
	r.mu.Lock()
	if r.late == nil {
		r.late = map[string]lateMoney{}
	}
	if _, ok := r.late[u.TransactionID]; !ok {
		r.late[u.TransactionID] = lateMoney{
			LateTransfer: store.LateTransfer{
				ID: store.UnmatchedRefundID(u.ID), Amount: u.Amount,
				State: store.TransferStateOf(store.ProviderRefundRequested, false),
			},
			status: store.ProviderRefundRequested,
		}
	}
	hook := r.lateArrived
	r.mu.Unlock()
	if hook != nil {
		hook(orderID, u)
	}
}

func (r *InMemoryPaymentRepository) movedTransfer(id string, status store.ProviderRefundStatus, byHand bool) {
	r.mu.Lock()
	for paymentID, l := range r.late {
		if l.ID == id {
			l.status, l.State = status, store.TransferStateOf(status, byHand)
			r.late[paymentID] = l
		}
	}
	hook := r.transferMoved
	r.mu.Unlock()
	if hook != nil {
		hook(id, status, byHand)
	}
}

func (r *InMemoryPaymentRepository) lateOf(paymentID string) (lateMoney, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	l, ok := r.late[paymentID]
	return l, ok
}
