package fake

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (r *InMemoryWalletRepository) RequestPayoutTx(_ context.Context, p store.PayoutRequest) (store.PayoutRequest, error) {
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
			return r.readLocked(x), nil
		}
	}
	if l.money.erased[p.SellerID] {
		return store.PayoutRequest{}, store.ErrSellerErased
	}
	if r.bannedLocked(p.SellerID) {
		return store.PayoutRequest{}, store.ErrSellerBanned
	}
	if err := store.CheckWithdrawable(l.fundsLocked(p.SellerID, nil), p.Amount); err != nil {
		return store.PayoutRequest{}, err
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if _, taken := r.payouts[p.ID]; taken {
		return store.PayoutRequest{}, errors.New("insert payout request: duplicate id")
	}
	p.Status = store.PayoutStatusPending
	p.CreatedAt = time.Now()
	p.Version, p.UpdatedAt = 1, p.CreatedAt
	if _, err := l.books.write(books.PayoutBatch(p.ID, p.SellerID, p.Amount)); err != nil {
		return store.PayoutRequest{}, err
	}
	r.payouts[p.ID] = p
	return p, nil
}

func (r *InMemoryWalletRepository) ResolvePayoutTx(_ context.Context, id string, d store.PayoutDecision) (store.PayoutResolution, error) {
	l := r.ledger
	l.mu.Lock()
	defer l.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	cur, ok := r.payouts[id]
	if !ok {
		return store.PayoutResolution{}, store.ErrPayoutNotFound
	}
	cur = r.readLocked(cur)
	next, repeat, err := store.NextPayout(cur, d, time.Now())
	if err != nil {
		return store.PayoutResolution{}, err
	}
	if repeat {
		return store.PayoutResolution{PayoutRequest: cur, AlreadyResolved: true}, nil
	}
	switch next.Status {
	case store.PayoutStatusProcessing:
		if cur.AccountErased || cur.AccountNumber == "" {
			return store.PayoutResolution{}, store.ErrPayoutAccountErased
		}
		if !d.ReleaseBanned && r.bannedLocked(cur.SellerID) {
			return store.PayoutResolution{}, store.ErrSellerBanned
		}
		if funds := l.fundsLocked(cur.SellerID, &cur.CreatedAt); funds.Short() {
			return store.PayoutResolution{}, refused(store.ErrSellerBalanceShort, "balance", funds.Balance)
		}
	case store.PayoutStatusRejected, store.PayoutStatusFailed:
		if _, requested := l.books.batches[books.PayoutBatch(cur.ID, cur.SellerID, cur.Amount).ID]; !requested {
			return store.PayoutResolution{}, store.ErrPayoutEntryMissing
		}
		back := books.PayoutBackBatch(cur.ID, cur.SellerID, cur.Amount)
		if cur.AccountErased {
			back = books.PayoutUnclaimedBatch(cur.ID, cur.SellerID, cur.Amount)
		}
		if _, err := l.books.write(back); err != nil {
			return store.PayoutResolution{}, err
		}
		if store.SellerAmount(back) != 0 {
			if err := l.money.afterEntries(store.Entered{SellerID: cur.SellerID, Batches: []books.Batch{back}}); err != nil {
				return store.PayoutResolution{}, err
			}
		}
	}
	r.payouts[id] = next
	if !next.AccountErased {
		l.money.payouts = append(l.money.payouts, next)
	}
	return store.PayoutResolution{PayoutRequest: next}, nil
}

func (r *InMemoryWalletRepository) EraseAccount(_ context.Context, userID string) error {
	l := r.ledger
	l.mu.Lock()
	defer l.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	l.money.erased[userID] = true
	for id, p := range r.payouts {
		if p.SellerID == userID {
			p.AccountNumber, p.AccountName = "", ""
			r.payouts[id] = p
		}
	}
	return nil
}
