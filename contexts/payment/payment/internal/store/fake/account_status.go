package fake

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type accountStatus struct {
	status    string
	changedAt time.Time
}

func (r *InMemoryWalletRepository) ApplyAccountStatus(_ context.Context, userID, status string, changedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.statuses[userID]; !ok || old.changedAt.Before(changedAt) {
		r.statuses[userID] = accountStatus{status, changedAt}
	}
	return nil
}

func (r *InMemoryWalletRepository) BannedSellers(_ context.Context, sellerIDs []string) (map[string]bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	banned := make(map[string]bool)
	for _, id := range sellerIDs {
		if r.bannedLocked(id) {
			banned[id] = true
		}
	}
	return banned, nil
}

func (r *InMemoryWalletRepository) bannedLocked(userID string) bool {
	return r.statuses[userID].status == store.AccountStatusBanned
}
