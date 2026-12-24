package fake

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (r *InMemoryWalletRepository) RequestPayoutTx(_ context.Context, hold store.Holdback, p store.PayoutRequest) (store.PayoutRequest, error) {
	l := r.ledger
	if p.Amount <= 0 {
		return store.PayoutRequest{}, store.ErrInvalidAmount
	}
	if p.IdempotencyKey == "" {
		return store.PayoutRequest{}, store.ErrPayoutKeyRequired
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, x := range r.payouts {
		if x.SellerID == p.SellerID && x.IdempotencyKey == p.IdempotencyKey {
			if x.Amount != p.Amount {
				return store.PayoutRequest{}, store.ErrPayoutKeyConflict
			}
			return x, nil
		}
	}
	var balance int64
	for _, x := range l.entries {
		if x.SellerID == p.SellerID {
			balance += x.Amount
		}
	}
	if err := store.CheckWithdrawable(balance, p.Amount, l.heldCreditsLocked(p.SellerID, hold), hold); err != nil {
		return store.PayoutRequest{}, err
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if _, taken := r.payouts[p.ID]; taken {
		return store.PayoutRequest{}, errors.New("insert payout request: duplicate id")
	}
	entry := l.appendLocked(store.LedgerEntry{
		SellerID:    p.SellerID,
		Type:        store.LedgerTypePayout,
		Amount:      -p.Amount,
		Status:      store.LedgerStatusPending,
		ReferenceID: store.PayoutDebitReference(p.SellerID, p.IdempotencyKey),
	})
	p.Status = store.PayoutStatusPending
	p.LedgerEntryID = entry.ID
	p.CreatedAt = time.Now()
	r.payouts[p.ID] = p
	return p, nil
}

func (r *InMemoryWalletRepository) ResolvePayoutTx(_ context.Context, hold store.Holdback, id string, outcome store.PayoutStatus, reason string, resolver string) (store.PayoutResolution, error) {
	l := r.ledger
	entryStatus := ""
	switch outcome {
	case store.PayoutStatusCompleted:
		entryStatus = store.LedgerStatusCompleted
	case store.PayoutStatusRejected:
		entryStatus = store.LedgerStatusRejected
	default:
		return store.PayoutResolution{}, store.ErrInvalidPayoutOutcome
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	cur, ok := r.payouts[id]
	if !ok {
		return store.PayoutResolution{}, store.ErrPayoutNotFound
	}
	if cur.Status == outcome {
		return store.PayoutResolution{PayoutRequest: cur, AlreadyResolved: true}, nil
	}
	if cur.Status != store.PayoutStatusPending {
		return store.PayoutResolution{}, store.ErrPayoutNotResolvable
	}
	if outcome == store.PayoutStatusCompleted && l.fundsLocked(cur.SellerID, hold).Short() {
		return store.PayoutResolution{}, store.ErrSellerBalanceShort
	}
	moved := 0
	for i := range l.entries {
		if l.entries[i].ID == cur.LedgerEntryID && l.entries[i].Type == store.LedgerTypePayout && l.entries[i].Status == store.LedgerStatusPending {
			l.entries[i].Status = entryStatus
			moved++
		}
	}
	if outcome == store.PayoutStatusRejected && moved != 1 {
		return store.PayoutResolution{}, store.ErrPayoutEntryMissing
	}
	if outcome == store.PayoutStatusRejected {
		l.appendLocked(store.LedgerEntry{
			SellerID:    cur.SellerID,
			Type:        store.LedgerTypePayout,
			Amount:      cur.Amount,
			Status:      store.LedgerStatusRejected,
			ReferenceID: store.PayoutReversalReference(cur.ID),
		})
	}
	cur.Status = outcome
	cur.ResolutionReason = reason
	cur.ResolvedBy = resolver
	cur.ResolvedAt = time.Now()
	r.payouts[id] = cur
	return store.PayoutResolution{PayoutRequest: cur}, nil
}
