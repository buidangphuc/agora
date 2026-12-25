package storefake

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

// InMemoryVoucherRepository is the DB-less backend used when DATABASE_ENABLED=false
// and in unit tests.
type InMemoryVoucherRepository struct {
	mu       sync.RWMutex
	vouchers map[string]store.Voucher // keyed by id
	saves    map[string]map[string]bool
	reserved func(voucherID string) bool
}

func NewInMemoryVoucherRepository() *InMemoryVoucherRepository {
	return &InMemoryVoucherRepository{
		vouchers: make(map[string]store.Voucher),
		saves:    make(map[string]map[string]bool),
		reserved: func(string) bool { return false },
	}
}

func (r *InMemoryVoucherRepository) Create(_ context.Context, v store.Voucher) (store.Voucher, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v.ID == "" {
		v.ID = store.NewID()
	}
	for _, existing := range r.vouchers {
		if existing.Code == v.Code {
			return store.Voucher{}, fmt.Errorf("voucher code %q already exists", v.Code)
		}
	}
	if v.Kind == 0 {
		v.Kind = store.VoucherKindStandard
	}
	v.Active = true
	v.DeactivatedAt = time.Time{}
	r.vouchers[v.ID] = v
	return v, nil
}

func (r *InMemoryVoucherRepository) GetByCode(_ context.Context, code string) (store.Voucher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, v := range r.vouchers {
		if v.Code == code {
			return v, nil
		}
	}
	return store.Voucher{}, store.ErrVoucherNotFound
}

func (r *InMemoryVoucherRepository) GetByID(_ context.Context, id string) (store.Voucher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.vouchers[id]
	if !ok {
		return store.Voucher{}, store.ErrVoucherNotFound
	}
	return v, nil
}

func (r *InMemoryVoucherRepository) List(_ context.Context, sellerID string, limit, offset int) ([]store.Voucher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var all []store.Voucher
	for _, v := range r.vouchers {
		if v.SellerID == sellerID && v.OwnerUserID == "" && v.ArchivedAt.IsZero() && (sellerID == "" || v.Scope != 2) {
			all = append(all, v)
		}
	}
	// Deterministic order (by code) so pagination is stable in the DB-less path.
	sort.Slice(all, func(i, j int) bool { return all[i].Code < all[j].Code })
	if offset >= len(all) {
		return nil, nil
	}
	all = all[offset:]
	if limit > 0 && limit < len(all) {
		all = all[:limit]
	}
	return all, nil
}

func (r *InMemoryVoucherRepository) ListForUser(_ context.Context, userID string, now time.Time, limit int) ([]store.Voucher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.Voucher
	for _, v := range r.vouchers {
		v.Saved = r.saves[userID][v.ID]
		if (v.OwnerUserID != userID && !v.Saved) || !v.Active {
			continue
		}
		if v.Quota > 0 && v.Used >= v.Quota {
			continue
		}
		if !v.StartsAt.IsZero() && v.StartsAt.After(now) {
			continue
		}
		if !v.EndsAt.IsZero() && !v.EndsAt.After(now) {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case (a.OwnerUserID == "") != (b.OwnerUserID == ""):
			return a.OwnerUserID != ""
		case a.EndsAt.IsZero() != b.EndsAt.IsZero():
			return !a.EndsAt.IsZero()
		case !a.EndsAt.Equal(b.EndsAt):
			return a.EndsAt.Before(b.EndsAt)
		}
		return a.Code < b.Code
	})
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (r *InMemoryVoucherRepository) IncrementUsed(_ context.Context, id string, delta int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.vouchers[id]
	if !ok {
		return store.ErrVoucherNotFound
	}
	v.Used += delta
	r.vouchers[id] = v
	return nil
}

func (r *InMemoryVoucherRepository) Deactivate(_ context.Context, id string, at time.Time) (store.Voucher, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.vouchers[id]
	if !ok {
		return store.Voucher{}, store.ErrVoucherNotFound
	}
	if v.DeactivatedAt.IsZero() {
		v.DeactivatedAt = at
	}
	v.Active = false
	r.vouchers[id] = v
	return v, nil
}

func (r *InMemoryVoucherRepository) Update(_ context.Context, id string, u store.VoucherUpdate) (store.Voucher, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.vouchers[id]
	if !ok {
		return store.Voucher{}, store.ErrVoucherNotFound
	}
	if !v.Active {
		return store.Voucher{}, store.ErrVoucherInactive
	}
	if u.ChangesPerUser() && v.Kind != store.VoucherKindStandard {
		return store.Voucher{}, store.ErrVoucherKind
	}
	if u.Quota > 0 && (v.Quota <= 0 || u.Quota < v.Quota || u.Quota < v.Used) {
		return store.Voucher{}, store.ErrVoucherQuota
	}
	if u.Quota > 0 {
		v.Quota = u.Quota
	}
	if !u.EndsAt.IsZero() {
		v.EndsAt = u.EndsAt
	}
	if u.PerUserLimit != nil {
		v.PerUserLimit = *u.PerUserLimit
	}
	if u.NewUserOnly != nil {
		v.NewUserOnly = *u.NewUserOnly
	}
	r.vouchers[id] = v
	return v, nil
}

func (r *InMemoryVoucherRepository) Save(_ context.Context, userID, voucherID string, now time.Time, limit int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.vouchers[voucherID]; !ok {
		return store.ErrVoucherNotFound
	}
	if r.saves[userID] == nil {
		r.saves[userID] = make(map[string]bool)
	}
	saves := r.saves[userID]
	for id := range saves {
		if !r.vouchers[id].Runs(now) {
			delete(saves, id)
		}
	}
	if !saves[voucherID] && len(saves) >= limit {
		return store.ErrSaveLimit
	}
	saves[voucherID] = true
	return nil
}

func (r *InMemoryVoucherRepository) Unsave(_ context.Context, userID, voucherID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.saves[userID], voucherID)
	return nil
}

func (r *InMemoryVoucherRepository) Delete(_ context.Context, id string, now time.Time, confirm store.DeletionConfirm) (bool, error) {
	reserved := r.reserved(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.vouchers[id]
	if !ok {
		return false, store.ErrVoucherNotFound
	}
	if err := v.CheckDeletable(now); err != nil {
		return false, err
	}
	if err := confirm(v, reserved); err != nil {
		return false, err
	}
	for _, saves := range r.saves {
		delete(saves, id)
	}
	if !reserved {
		delete(r.vouchers, id)
		return false, nil
	}
	v.Active, v.ArchivedAt = false, now
	if v.DeactivatedAt.IsZero() {
		v.DeactivatedAt = now
	}
	r.vouchers[id] = v
	return true, nil
}

func (r *InMemoryVoucherRepository) Ping(_ context.Context) error { return nil }
