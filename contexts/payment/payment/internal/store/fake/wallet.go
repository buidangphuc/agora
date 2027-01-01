package fake

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type InMemoryWalletRepository struct {
	mu       sync.RWMutex
	payouts  map[string]store.PayoutRequest // keyed by id
	ledger   *InMemoryLedgerRepository
	statuses map[string]accountStatus
}

func NewInMemoryWalletRepository(ledger *InMemoryLedgerRepository) *InMemoryWalletRepository {
	r := &InMemoryWalletRepository{payouts: make(map[string]store.PayoutRequest), ledger: ledger, statuses: make(map[string]accountStatus)}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	ledger.payoutStatus = func(id string) store.PayoutStatus {
		r.mu.RLock()
		defer r.mu.RUnlock()
		return r.payouts[id].Status
	}
	return r
}

func (r *InMemoryWalletRepository) readLocked(p store.PayoutRequest) store.PayoutRequest {
	p.AccountErased = r.ledger.money.erased[p.SellerID]
	return p
}

func (r *InMemoryWalletRepository) GetPayoutRequest(_ context.Context, id string) (store.PayoutRequest, error) {
	r.ledger.mu.RLock()
	defer r.ledger.mu.RUnlock()
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.payouts[id]
	if !ok {
		return store.PayoutRequest{}, store.ErrPayoutNotFound
	}
	return r.readLocked(p), nil
}

func (r *InMemoryWalletRepository) ListPayoutRequestsBySellerID(_ context.Context, sellerID string) ([]store.PayoutRequest, error) {
	r.ledger.mu.RLock()
	defer r.ledger.mu.RUnlock()
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []store.PayoutRequest
	for _, p := range r.payouts {
		if p.SellerID == sellerID {
			result = append(result, r.readLocked(p))
		}
	}
	// Sort by CreatedAt desc
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[i].CreatedAt.Before(result[j].CreatedAt) {
				result[i], result[j] = result[j], result[i]
			}
		}
	}
	return result, nil
}

func (r *InMemoryWalletRepository) ListPayouts(_ context.Context, f store.PayoutFilter, after store.PayoutCursor, limit int) ([]store.PayoutRequest, int64, error) {
	r.ledger.mu.RLock()
	defer r.ledger.mu.RUnlock()
	r.mu.RLock()
	defer r.mu.RUnlock()

	order := func(p store.PayoutRequest, c store.PayoutCursor) int {
		return cmp.Or(p.CreatedAt.Compare(c.CreatedAt), cmp.Compare(p.ID, c.ID))
	}
	var total int64
	var result []store.PayoutRequest
	for _, p := range r.payouts {
		var matches bool
		switch {
		case f.TransferCode != "":
			matches = p.TransferCode == f.TransferCode
		case f.Unclaimed:
			matches = p.Unclaimed
		default:
			matches = p.Status == f.Status
		}
		if !matches {
			continue
		}
		total++
		if f.TransferCode != "" || order(p, after) > 0 {
			result = append(result, r.readLocked(p))
		}
	}
	slices.SortFunc(result, func(a, b store.PayoutRequest) int {
		return order(a, store.PayoutCursor{CreatedAt: b.CreatedAt, ID: b.ID})
	})
	return result[:min(limit, len(result))], total, nil
}
