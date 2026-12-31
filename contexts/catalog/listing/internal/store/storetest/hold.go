package storetest

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func (w *InMemoryTxWriter) HoldSellerListings(ctx context.Context, userID, _ string, _ time.Time, enqueue store.EnqueueFn) (int, error) {
	return w.moveSeller(ctx, userID, enqueue, func(l store.Listing) (store.Listing, bool) {
		if l.Status != store.StatusPublished && l.Status != store.StatusPendingReview {
			return l, false
		}
		w.heldPrior[l.ID] = l.Status
		l.Status = store.StatusHeld
		l.ModerationReasonCode = store.ReasonSellerEnforcement
		return l, true
	})
}

func (w *InMemoryTxWriter) RestoreSellerListings(ctx context.Context, userID, _ string, _ time.Time, enqueue store.EnqueueFn) (int, error) {
	return w.moveSeller(ctx, userID, enqueue, func(l store.Listing) (store.Listing, bool) {
		prior, ok := w.heldPrior[l.ID]
		if l.Status != store.StatusHeld || !ok {
			return l, false
		}
		delete(w.heldPrior, l.ID)
		l.Status = prior
		l.ModerationReasonCode = ""
		return l, true
	})
}

func (w *InMemoryTxWriter) moveSeller(ctx context.Context, userID string, enqueue store.EnqueueFn, change func(store.Listing) (store.Listing, bool)) (int, error) {
	w.mu.Lock()
	if w.heldPrior == nil {
		w.heldPrior = map[string]store.ListingStatus{}
	}
	w.mu.Unlock()
	w.repo.mu.RLock()
	var mine []store.Listing
	for _, l := range w.repo.byID {
		if l.SellerID == userID {
			mine = append(mine, l)
		}
	}
	w.repo.mu.RUnlock()
	n := 0
	for _, l := range mine {
		w.mu.Lock()
		out, ok := change(l)
		w.mu.Unlock()
		if !ok {
			continue
		}
		if _, err := w.UpdateTx(ctx, out, enqueue); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
