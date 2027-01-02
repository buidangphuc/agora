package fake

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type attemptRow struct {
	store.Attempt
	nextCheck time.Time
}

type receiptRow struct {
	store.Receipt
	nextTry time.Time
}

type InMemoryAttemptStore struct {
	mu        sync.Mutex
	payments  *InMemoryPaymentRepository
	writer    store.PaymentTxWriter
	attempts  map[string]*attemptRow
	receipts  map[string]*receiptRow
	unmatched []store.Unmatched
	refunds   map[string]*store.ProviderRefund
}

func NewInMemoryAttemptStore(payments *InMemoryPaymentRepository, writer store.PaymentTxWriter) *InMemoryAttemptStore {
	return &InMemoryAttemptStore{
		payments: payments, writer: writer,
		attempts: map[string]*attemptRow{}, receipts: map[string]*receiptRow{},
		refunds: map[string]*store.ProviderRefund{},
	}
}

func receiptKey(provider, txnID string) string { return provider + "/" + txnID }

func (s *InMemoryAttemptStore) viewLocked(ctx context.Context, row *attemptRow) store.Attempt {
	a := row.Attempt
	a.Items = slices.Clone(row.Items)
	for i, it := range a.Items {
		if t, err := s.payments.GetTransaction(ctx, it.TransactionID); err == nil {
			a.Items[i].Status = t.Status
		}
	}
	for _, r := range s.receipts {
		if r.AttemptID == a.ID && !r.Done {
			a.Confirming = true
		}
	}
	return a
}

func (s *InMemoryAttemptStore) OpenAttempt(ctx context.Context, n store.NewAttempt) (store.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := slices.Compact(slices.Sorted(slices.Values(n.TransactionIDs)))
	txs := map[string]store.PaymentTransaction{}
	for _, id := range ids {
		t, err := s.payments.GetTransaction(ctx, id)
		if err != nil {
			return store.Attempt{}, err
		}
		txs[id] = t
	}
	var sharing []store.Attempt
	for _, row := range s.attempts {
		a := s.viewLocked(ctx, row)
		if a.Status != store.AttemptStarted && !a.Confirming {
			continue
		}
		if slices.ContainsFunc(a.Items, func(it store.AttemptItem) bool { return slices.Contains(ids, it.TransactionID) }) {
			sharing = append(sharing, a)
		}
	}
	a, superseded, err := store.PlanAttempt(n, ids, txs, sharing)
	if err != nil || a.ID != "" {
		return a, err
	}
	for _, id := range superseded {
		s.attempts[id].Status = store.AttemptSuperseded
	}
	a.ID = uuid.NewString()
	s.attempts[a.ID] = &attemptRow{Attempt: a, nextCheck: n.CheckAt}
	return a, nil
}

func (s *InMemoryAttemptStore) SetAttemptRedirect(_ context.Context, id, providerRef, redirectURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, ok := s.attempts[id]; ok {
		row.ProviderRef, row.RedirectURL = providerRef, redirectURL
	}
	return nil
}

func (s *InMemoryAttemptStore) GetAttempt(ctx context.Context, id string) (store.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.attempts[id]
	if !ok {
		return store.Attempt{}, store.ErrAttemptNotFound
	}
	return s.viewLocked(ctx, row), nil
}

func (s *InMemoryAttemptStore) FailAttempt(ctx context.Context, id, providerRef string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.attempts[id]
	if !ok || row.Status != store.AttemptStarted {
		return nil
	}
	for _, r := range s.receipts {
		if r.AttemptID == id {
			return nil
		}
	}
	row.Status = store.AttemptFailed
	for _, it := range row.Items {
		if _, err := s.payments.UpdateTransactionStatus(ctx, it.TransactionID, store.PaymentStatusFailed, providerRef); err != nil && !errors.Is(err, store.ErrNotSettleable) {
			return err
		}
	}
	return nil
}

func (s *InMemoryAttemptStore) ClaimAttempts(ctx context.Context, now, next time.Time, limit int) ([]store.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Attempt
	for _, row := range s.attempts {
		if len(out) < limit && !row.nextCheck.IsZero() && !row.nextCheck.After(now) {
			row.nextCheck = next
			out = append(out, s.viewLocked(ctx, row))
		}
	}
	return out, nil
}

func (s *InMemoryAttemptStore) CloseAttempt(_ context.Context, id string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, ok := s.attempts[id]; ok {
		row.nextCheck = time.Time{}
		if row.Status == store.AttemptStarted {
			row.Status = store.AttemptExpired
		}
	}
	return nil
}

func (s *InMemoryAttemptStore) RecordReceipt(_ context.Context, r store.Receipt, retryAt time.Time) (store.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := receiptKey(r.Provider, r.ProviderTxnID)
	if row, ok := s.receipts[key]; ok {
		return row.Receipt, nil
	}
	s.receipts[key] = &receiptRow{Receipt: r, nextTry: retryAt}
	return r, nil
}

func (s *InMemoryAttemptStore) SettleReceipt(ctx context.Context, in store.ReceiptSettlement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payments.settling.Lock()
	defer s.payments.settling.Unlock()
	r, ok := s.receipts[receiptKey(in.Provider, in.ProviderTxnID)]
	if !ok {
		return errors.New("receipt not found")
	}
	if r.Done {
		return nil
	}
	var attempt *store.Attempt
	row := s.attempts[r.AttemptID]
	if row != nil {
		a := s.viewLocked(ctx, row)
		attempt = &a
	}
	plan, err := store.PlanReceipt(r.Receipt, attempt, in.Orders)
	if err != nil {
		return err
	}
	for _, it := range plan.Settle {
		if _, err := s.writer.SettleTx(ctx, it.TransactionID, store.PaymentStatusPaid, r.ProviderTxnID, in.Event); err != nil {
			return err
		}
		s.payments.LinkReceipt(it.TransactionID, r.Provider, r.ProviderTxnID, r.Amount)
	}
	for _, it := range plan.Void {
		if _, err := s.payments.UpdateTransactionStatus(ctx, it.TransactionID, store.PaymentStatusCancelled, ""); err != nil && !errors.Is(err, store.ErrNotSettleable) {
			return err
		}
	}
	for _, u := range plan.Unmatched {
		u.CreatedAt = time.Now()
		s.unmatched = append(s.unmatched, u)
		id := store.UnmatchedRefundID(u.ID)
		s.refunds[id] = &store.ProviderRefund{
			ID: id, Provider: u.Provider, ProviderTxnID: u.ProviderTxnID, Amount: u.Amount,
			Status: store.ProviderRefundRequested, UnmatchedReason: u.Reason, CreatedAt: u.CreatedAt, Version: 1,
		}
		if u.Reason == store.UnmatchedOrderCancelled {
			i := slices.IndexFunc(attempt.Items, func(it store.AttemptItem) bool { return it.TransactionID == u.TransactionID })
			s.payments.arrivedLate(attempt.Items[i].OrderID, u)
		}
		s.tellLooseLocked(id)
	}
	if plan.Settled {
		row.Status = store.AttemptSettled
		row.nextCheck = in.LastCheckAt(row.ExpiresAt)
	}
	r.Done = true
	return nil
}

func (s *InMemoryAttemptStore) tellLooseLocked(refundID string) {
	i := slices.IndexFunc(s.unmatched, func(u store.Unmatched) bool { return store.UnmatchedRefundID(u.ID) == refundID })
	if i < 0 || s.payments.looseMoved == nil {
		return
	}
	u := s.unmatched[i]
	r := s.receipts[receiptKey(u.Provider, u.ProviderTxnID)]
	if r == nil {
		return
	}
	a := s.attempts[r.AttemptID]
	if a == nil {
		return
	}
	first := slices.IndexFunc(s.unmatched, func(o store.Unmatched) bool {
		return o.TransactionID == u.TransactionID && o.Reason == u.Reason
	})
	if u.Reason == store.UnmatchedOrderCancelled && first == i {
		return
	}
	var orderID string
	if len(a.Items) == 1 {
		orderID = a.Items[0].OrderID
	}
	if j := slices.IndexFunc(a.Items, func(it store.AttemptItem) bool { return it.TransactionID == u.TransactionID }); j >= 0 {
		orderID = a.Items[j].OrderID
	}
	p := s.refunds[refundID]
	s.payments.looseMoved(store.UnmatchedChange{
		ID: u.ID, BuyerID: a.BuyerID, OrderID: orderID, Amount: u.Amount, Reason: u.Reason,
		State: store.TransferStateOf(p.Status, p.PaidByHand), Method: a.Method, Version: p.Version, At: time.Now().UTC(),
	})
}

func (s *InMemoryAttemptStore) ClaimReceipts(_ context.Context, now, next time.Time, limit int) ([]store.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Receipt
	for _, r := range s.receipts {
		if len(out) < limit && !r.Done && !r.nextTry.After(now) {
			r.nextTry = next
			out = append(out, r.Receipt)
		}
	}
	return out, nil
}

func (s *InMemoryAttemptStore) UnmatchedMoney(_ context.Context, attemptID string) ([]store.Unmatched, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Unmatched
	for _, u := range s.unmatched {
		if r := s.receipts[receiptKey(u.Provider, u.ProviderTxnID)]; r != nil && r.AttemptID == attemptID {
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b store.Unmatched) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (s *InMemoryAttemptStore) PutProviderRefund(p store.ProviderRefund) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refunds[p.ID] = &p
}

func openRefund(p *store.ProviderRefund) bool {
	return p != nil && (p.Status == store.ProviderRefundRequested || p.Status == store.ProviderRefundSent)
}

func (s *InMemoryAttemptStore) ClaimProviderRefund(_ context.Context, now, next time.Time) (*store.ProviderRefund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.refunds {
		if openRefund(p) && !p.NextTryAt.After(now) {
			p.NextTryAt = next
			claimed := *p
			return &claimed, nil
		}
	}
	return nil, nil
}

func (s *InMemoryAttemptStore) MarkRefundSent(_ context.Context, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.refunds[id]
	if !openRefund(p) {
		return false, nil
	}
	p.Status = store.ProviderRefundSent
	return true, nil
}

func (s *InMemoryAttemptStore) SaveRefundTry(_ context.Context, id string, t store.RefundTry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.refunds[id]; openRefund(p) {
		p.Status, p.LastErrorCode, p.Tries, p.NextTryAt = t.Status, t.ErrorCode, t.Tries, t.NextTryAt
		if t.ProviderRef != "" {
			p.ProviderRef = t.ProviderRef
		}
		s.payments.movedTransfer(id, p.Status, false)
		if store.TransferStateOf(p.Status, false) != store.TransferStateOf(store.ProviderRefundRequested, false) {
			p.Version++
			s.tellLooseLocked(id)
		}
	}
	return nil
}

func (s *InMemoryAttemptStore) GetProviderRefund(_ context.Context, id string) (store.ProviderRefund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.refunds[id]
	if !ok {
		return store.ProviderRefund{}, store.ErrProviderRefundNotFound
	}
	return *p, nil
}

func (s *InMemoryAttemptStore) ListProviderRefunds(_ context.Context, f store.ProviderRefundFilter, limit int) ([]store.ProviderRefund, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.ProviderRefund
	var total int64
	for _, p := range s.refunds {
		if (f.Status != 0 && p.Status != f.Status) || (f.UnmatchedOnly && p.UnmatchedReason == 0) || (f.OrderID != "" && p.OrderID != f.OrderID) {
			continue
		}
		total++
		if p.CreatedAt.After(f.AfterCreated) || (p.CreatedAt.Equal(f.AfterCreated) && p.ID > f.AfterID) {
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b store.ProviderRefund) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out[:min(limit, len(out))], total, nil
}

func (s *InMemoryAttemptStore) DecideProviderRefund(_ context.Context, id string, d store.RefundDecision) (store.ProviderRefund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.refunds[id]
	if !ok {
		return store.ProviderRefund{}, store.ErrProviderRefundNotFound
	}
	if p.Status != store.ProviderRefundFailed {
		return store.ProviderRefund{}, store.ErrRefundNotFailed
	}
	if d.BankReference != "" {
		for _, other := range s.refunds {
			if other.BankReference == d.BankReference {
				return store.ProviderRefund{}, store.ErrBankReferenceTaken
			}
		}
	}
	p.ByHandReason = d.ByHandReason
	p.Status, p.PaidByHand, p.Note, p.NextTryAt, p.Tries = d.Status, d.PaidByHand, d.Note, d.NextTryAt, 0
	p.BankReference = d.BankReference
	s.payments.movedTransfer(id, p.Status, p.PaidByHand)
	p.Version++
	s.tellLooseLocked(id)
	return *p, nil
}

var _ store.AttemptStore = (*InMemoryAttemptStore)(nil)

type InMemoryMockProviderStore struct {
	mu       sync.Mutex
	payments []store.MockProviderPayment
	refunds  map[string]store.MockProviderRefund
}

func NewInMemoryMockProviderStore() *InMemoryMockProviderStore {
	return &InMemoryMockProviderStore{refunds: map[string]store.MockProviderRefund{}}
}

func (s *InMemoryMockProviderStore) RecordMockPayment(_ context.Context, p store.MockProviderPayment) (store.MockProviderPayment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, old := range s.payments {
		if old.ProviderTxnID == p.ProviderTxnID {
			return old, nil
		}
	}
	s.payments = append(s.payments, p)
	return p, nil
}

func (s *InMemoryMockProviderStore) MockPayments(_ context.Context, attemptID string) ([]store.MockProviderPayment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.MockProviderPayment
	for _, p := range s.payments {
		if p.AttemptID == attemptID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *InMemoryMockProviderStore) SendMockRefund(_ context.Context, r store.MockProviderRefund, failures int) (store.MockProviderRefund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.refunds[r.ID]; ok {
		r = old
	}
	r.Sends++
	r.Paid = r.Paid || r.Sends > failures
	s.refunds[r.ID] = r
	return r, nil
}

func (s *InMemoryMockProviderStore) MockRefund(_ context.Context, id string) (store.MockProviderRefund, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.refunds[id]
	return r, ok, nil
}

var _ store.MockProviderStore = (*InMemoryMockProviderStore)(nil)
