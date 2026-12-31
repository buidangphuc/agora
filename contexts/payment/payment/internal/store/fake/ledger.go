package fake

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type InMemoryLedgerRepository struct {
	mu             sync.RWMutex
	entries        []store.LedgerEntry
	seq            int64 // monotonic tiebreaker so ordering is deterministic in tests
	seqByID        map[string]int64
	refunds        *refundIndex
	orderOfPayment func(string) string
	books          *memoryBooks
	payoutStatus   func(string) store.PayoutStatus
}

func NewInMemoryLedgerRepository() *InMemoryLedgerRepository {
	return &InMemoryLedgerRepository{seqByID: make(map[string]int64), books: newMemoryBooks()}
}

// appendLocked appends e; callers hold r.mu for writing.
func (r *InMemoryLedgerRepository) appendLocked(e store.LedgerEntry) store.LedgerEntry {
	e = store.NormalizeEntry(e)
	r.seq++
	r.seqByID[e.ID] = r.seq
	r.entries = append(r.entries, e)
	return e
}

// byReferenceLocked finds the entry of type typ for ref; callers hold r.mu.
func (r *InMemoryLedgerRepository) byReferenceLocked(typ, ref string) (store.LedgerEntry, bool) {
	for _, x := range r.entries {
		if ref != "" && x.Type == typ && x.ReferenceID == ref {
			return x, true
		}
	}
	return store.LedgerEntry{}, false
}

// appendOnceLocked mirrors insertLedgerOnce; callers hold r.mu for writing.
func (r *InMemoryLedgerRepository) appendOnceLocked(e store.LedgerEntry) (store.LedgerEntry, bool, error) {
	if e.ReferenceID == "" {
		return store.LedgerEntry{}, false, store.ErrReferenceRequired
	}
	if existing, ok := r.byReferenceLocked(e.Type, e.ReferenceID); ok {
		return existing, false, nil
	}
	return r.appendLocked(e), true, nil
}

func (r *InMemoryLedgerRepository) AppendEntry(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.appendLocked(e), nil
}

// AppendReleased is AppendEntry. Test seeding only.
func (r *InMemoryLedgerRepository) AppendReleased(ctx context.Context, e store.LedgerEntry) (store.LedgerEntry, error) {
	return r.AppendEntry(ctx, e)
}

func (r *InMemoryLedgerRepository) AppendEntryOnce(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.appendOnceLocked(e)
}

// AppendDebit checks the balance and the hold and appends the debit under one write lock.
func (r *InMemoryLedgerRepository) AppendDebit(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, error) {
	if e.Amount >= 0 {
		return store.LedgerEntry{}, store.ErrInvalidAmount
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := store.CheckWithdrawable(r.fundsLocked(e.SellerID, nil), -e.Amount); err != nil {
		return store.LedgerEntry{}, err
	}
	return r.appendLocked(e), nil
}

// ChargeFee mirrors the Postgres version under one write lock.
func (r *InMemoryLedgerRepository) ChargeFee(_ context.Context, sellerID string, amount int64, referenceID string) (string, bool, error) {
	if amount <= 0 {
		return "", false, store.ErrInvalidAmount
	}
	if referenceID == "" {
		return "", false, store.ErrReferenceRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	batch := books.FeeBatch(sellerID, referenceID, amount)
	if stored, ok := r.books.batches[batch.ID]; ok {
		if !stored.SameContent(batch) {
			return "", false, store.ErrFeeReferenceConflict
		}
		return batch.ID, false, nil
	}
	if r.fundsLocked(sellerID, nil).Balance < amount {
		return "", false, store.ErrInsufficientBalance
	}
	if _, err := r.books.write(batch); err != nil {
		return "", false, err
	}
	return batch.ID, true, nil
}

func (r *InMemoryLedgerRepository) Balance(_ context.Context, sellerID string) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.fundsLocked(sellerID, nil).Balance, nil
}

func (r *InMemoryLedgerRepository) ListEntries(_ context.Context, sellerID string, offset, limit int) ([]store.LedgerEntry, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var lines []store.LedgerEntry
	for _, b := range slices.Backward(r.books.ofSeller(sellerID)) {
		lines = append(lines, r.linesLocked(b)...)
	}
	total := int64(len(lines))
	if offset >= len(lines) {
		return nil, total, nil
	}
	return lines[offset:min(offset+limit, len(lines))], total, nil
}

func (r *InMemoryLedgerRepository) linesLocked(b books.Batch) []store.LedgerEntry {
	amounts := map[paymentv1.WalletTransactionType]int64{}
	for _, l := range b.Lines {
		if typ, ok := store.LineOf(b.Kind, l.Account); ok {
			amounts[typ] -= l.Amount
		}
	}
	payout := store.PayoutStatusUnspecified
	if (b.Kind == books.KindPayout || b.Kind == books.KindPayoutBack) && r.payoutStatus != nil {
		payout = r.payoutStatus(b.ReferenceID)
	}
	var out []store.LedgerEntry
	for _, typ := range slices.Sorted(maps.Keys(amounts)) {
		out = append(out, store.NewWalletEntry(b.SellerID, b.ID, b.ReferenceID, typ, amounts[typ], payout, r.books.at[b.ID]))
	}
	return out
}

var _ store.LedgerRepository = (*InMemoryLedgerRepository)(nil)

// fundsLocked mirrors sellerFundsSQL; callers hold r.mu.
func (r *InMemoryLedgerRepository) fundsLocked(sellerID string, since *time.Time) store.Withdrawal {
	var w store.Withdrawal
	orders := map[string]int64{}
	for _, b := range r.books.ofSeller(sellerID) {
		for _, l := range b.Lines {
			if l.Account != books.Seller {
				continue
			}
			w.Balance += l.Amount
			orders[b.OrderID] += l.Amount
			if since != nil && b.Kind == books.KindFee && r.books.at[b.ID].After(*since) {
				w.Fees -= l.Amount
			}
		}
	}
	for order, net := range orders {
		if order != "" && !r.books.released[order] {
			w.Held += max(0, net)
		}
	}
	w.Withdrawable = max(0, w.Balance-w.Held)
	return w
}

func (r *InMemoryLedgerRepository) XuIncome(context.Context, []string, time.Time) (map[string]store.XuIncome, error) {
	return map[string]store.XuIncome{}, nil
}

func (r *InMemoryLedgerRepository) SellerFunds(_ context.Context, sellerIDs []string) (map[string]store.Withdrawal, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]store.Withdrawal, len(sellerIDs))
	for _, id := range sellerIDs {
		out[id] = r.fundsLocked(id, nil)
	}
	return out, nil
}

func (r *InMemoryLedgerRepository) PayoutFunds(_ context.Context, payouts []store.PayoutRef) ([]store.Withdrawal, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]store.Withdrawal, len(payouts))
	for i, p := range payouts {
		out[i] = r.fundsLocked(p.SellerID, &p.RequestedAt)
	}
	return out, nil
}
