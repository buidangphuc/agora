package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type InMemoryLedgerRepository struct {
	mu      sync.RWMutex
	entries []store.LedgerEntry
	seq     int64 // monotonic tiebreaker so ordering is deterministic in tests
	seqByID map[string]int64
	// refunds is the settlement ledger's refund table (set by NewInMemorySettlementLedger):
	// hold-back maps a deduction to its payment through it.
	refunds        *refundIndex
	orderOfPayment func(string) string
	seeded         map[string]bool
	books          *memoryBooks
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

// AppendReleased is AppendEntry for a credit whose order can no longer be returned. Test
// seeding only.
func (r *InMemoryLedgerRepository) AppendReleased(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e = r.appendLocked(e)
	if r.seeded == nil {
		r.seeded = map[string]bool{}
	}
	r.seeded[e.ID] = true
	return e, nil
}

func (r *InMemoryLedgerRepository) AppendEntryOnce(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.appendOnceLocked(e)
}

// heldLocked mirrors heldCreditsSQL; callers hold r.mu.
func (r *InMemoryLedgerRepository) heldLocked(sellerID string) int64 {
	var held int64
	for _, c := range r.entries {
		if c.SellerID != sellerID || r.releasedLocked(c) {
			continue
		}
		switch {
		case c.Type == store.LedgerTypeOrderSettlement && c.Status == store.LedgerStatusCompleted:
			held += max(0, c.Amount+r.takenOfSaleLocked(c))
		case c.Type == store.LedgerTypeCodPlatformShare:
			held += max(0, c.Amount+r.takenOfShareLocked(c))
		}
	}
	return held
}

func (r *InMemoryLedgerRepository) releasedLocked(c store.LedgerEntry) bool {
	if r.seeded[c.ID] {
		return true
	}
	if r.refunds == nil {
		return false
	}
	switch c.Type {
	case store.LedgerTypeOrderSettlement:
		order := r.orderOfPayment(c.ReferenceID)
		return order != "" && r.refunds.isReleased(order)
	case store.LedgerTypeCodPlatformShare:
		return r.refunds.isReleased(c.ReferenceID)
	}
	return false
}

func (r *InMemoryLedgerRepository) takenOfSaleLocked(c store.LedgerEntry) int64 {
	var taken int64
	for _, d := range r.entries {
		if c.ReferenceID == "" {
			break
		}
		switch d.Type {
		case store.LedgerTypeRefundDeduction, store.LedgerTypeCommissionReversal, store.LedgerTypePlatformVoucherClawback, store.LedgerTypeXuClawback:
			if r.refunds == nil {
				continue
			}
			if pid, ok := r.refunds.paymentOf(d.ReferenceID); ok && pid == c.ReferenceID {
				taken += d.Amount
			}
		case store.LedgerTypeCommission:
			if d.ReferenceID == c.ReferenceID {
				taken += d.Amount
			}
		}
	}
	return taken
}

func (r *InMemoryLedgerRepository) takenOfShareLocked(c store.LedgerEntry) int64 {
	var taken int64
	for _, d := range r.entries {
		if d.Type == store.LedgerTypeCodShareReversal && r.refunds != nil && r.refunds.codOrderOf(d.ReferenceID) == c.ReferenceID {
			taken += d.Amount
		}
	}
	return taken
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

// AppendDebitOnce mirrors the Postgres version under one write lock.
func (r *InMemoryLedgerRepository) AppendDebitOnce(_ context.Context, e store.LedgerEntry) (store.LedgerEntry, bool, error) {
	if e.Amount >= 0 {
		return store.LedgerEntry{}, false, store.ErrInvalidAmount
	}
	if e.ReferenceID == "" {
		return store.LedgerEntry{}, false, store.ErrReferenceRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, ok := r.byReferenceLocked(e.Type, e.ReferenceID); ok {
		if existing.Amount != e.Amount || existing.SellerID != e.SellerID {
			return store.LedgerEntry{}, false, store.ErrFeeReferenceConflict
		}
		return existing, false, nil
	}
	if r.fundsLocked(e.SellerID, nil).Balance < -e.Amount {
		return store.LedgerEntry{}, false, store.ErrInsufficientBalance
	}
	return r.appendLocked(e), true, nil
}

func (r *InMemoryLedgerRepository) Balance(_ context.Context, sellerID string) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var balance int64
	for _, e := range r.entries {
		if e.SellerID == sellerID {
			balance += e.Amount
		}
	}
	return balance, nil
}

func (r *InMemoryLedgerRepository) ListEntries(_ context.Context, sellerID string, offset, limit int) ([]store.LedgerEntry, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var owned []store.LedgerEntry
	for _, e := range r.entries {
		if e.SellerID == sellerID {
			owned = append(owned, e)
		}
	}
	// Newest first: higher insertion sequence sorts earlier (matches created_at DESC).
	sort.SliceStable(owned, func(i, j int) bool {
		return r.seqByID[owned[i].ID] > r.seqByID[owned[j].ID]
	})

	total := int64(len(owned))
	if offset >= len(owned) {
		return nil, total, nil
	}
	end := offset + limit
	if end > len(owned) {
		end = len(owned)
	}
	page := make([]store.LedgerEntry, end-offset)
	copy(page, owned[offset:end])
	return page, total, nil
}

var _ store.LedgerRepository = (*InMemoryLedgerRepository)(nil)

func (r *InMemoryLedgerRepository) fundsLocked(sellerID string, since *time.Time) store.Withdrawal {
	var w store.Withdrawal
	for _, e := range r.entries {
		if e.SellerID != sellerID {
			continue
		}
		w.Balance += e.Amount
		if since != nil && e.Type == store.LedgerTypeSubscriptionFee && e.CreatedAt.After(*since) {
			w.Fees -= e.Amount
		}
	}
	w.Held = r.heldLocked(sellerID)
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
