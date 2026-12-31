package storefake

import (
	"context"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

// InMemoryReservationRepository is the DB-less backend used when DATABASE_ENABLED
// is false and in unit tests.
type InMemoryReservationRepository struct {
	mu           sync.RWMutex
	reservations map[string]store.Reservation // keyed by reservation_id
	vouchers     store.VoucherRepository
}

func NewInMemoryReservationRepository() *InMemoryReservationRepository {
	return &InMemoryReservationRepository{reservations: make(map[string]store.Reservation)}
}

func NewInMemoryReservationRepositoryWithVouchers(v store.VoucherRepository) *InMemoryReservationRepository {
	r := NewInMemoryReservationRepository()
	r.vouchers = v
	if fake, ok := v.(*InMemoryVoucherRepository); ok {
		fake.reserved = r.hasVoucher
	}
	return r
}

func (r *InMemoryReservationRepository) hasVoucher(voucherID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, res := range r.reservations {
		if res.VoucherID == voucherID {
			return true
		}
	}
	return false
}

func (r *InMemoryReservationRepository) Create(_ context.Context, res store.Reservation) (store.Reservation, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.reservations[res.ReservationID]; ok {
		return existing, false, nil
	}
	if res.ID == "" {
		res.ID = store.NewID()
	}
	if res.Status == "" {
		res.Status = store.ReservationReserved
	}
	r.reservations[res.ReservationID] = res
	return res, true, nil
}

func live(res store.Reservation, now time.Time) bool {
	return res.Status == store.ReservationReserved && (!res.BoundAt.IsZero() || res.ExpiresAt.After(now))
}

func (r *InMemoryReservationRepository) countLocked(voucherID, buyerID string, now time.Time) int {
	n := 0
	for _, res := range r.reservations {
		if res.VoucherID != voucherID || res.BuyerID != buyerID {
			continue
		}
		if res.Status == store.ReservationCommitted || live(res, now) {
			n++
		}
	}
	return n
}

func (r *InMemoryReservationRepository) liveLocked(voucherID string, now time.Time) int {
	n := 0
	for _, res := range r.reservations {
		if res.VoucherID == voucherID && live(res, now) {
			n++
		}
	}
	return n
}

func (r *InMemoryReservationRepository) CountActiveByBuyer(_ context.Context, voucherID, buyerID string, now time.Time) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.countLocked(voucherID, buyerID, now), nil
}

func (r *InMemoryReservationRepository) CountLive(_ context.Context, voucherID string, now time.Time) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.liveLocked(voucherID, now), nil
}

func (r *InMemoryReservationRepository) CreateGuarded(ctx context.Context, res store.Reservation, g store.ReserveGuard, now time.Time) (store.Reservation, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.reservations[res.ReservationID]; ok {
		return existing, false, nil
	}
	if g.PerUserLimit > 0 && r.countLocked(res.VoucherID, res.BuyerID, now) >= g.PerUserLimit {
		return store.Reservation{}, false, store.ErrPerUserLimit
	}
	if g.Quota > 0 {
		var used int64
		if r.vouchers != nil {
			v, err := r.vouchers.GetByID(ctx, res.VoucherID)
			if err != nil {
				return store.Reservation{}, false, err
			}
			used = v.Used
		}
		if used+int64(r.liveLocked(res.VoucherID, now)) >= g.Quota {
			return store.Reservation{}, false, store.ErrQuotaExhausted
		}
	}
	if res.ID == "" {
		res.ID = store.NewID()
	}
	if res.Status == "" {
		res.Status = store.ReservationReserved
	}
	r.reservations[res.ReservationID] = res
	return res, true, nil
}

func (r *InMemoryReservationRepository) GetByReservationID(_ context.Context, reservationID string) (store.Reservation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return store.Reservation{}, store.ErrReservationNotFound
	}
	return res, nil
}

func (r *InMemoryReservationRepository) UpdateStatus(_ context.Context, reservationID, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return store.ErrReservationNotFound
	}
	res.Status = status
	r.reservations[reservationID] = res
	return nil
}

func (r *InMemoryReservationRepository) Commit(ctx context.Context, reservationID string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return false, nil
	}
	if res.Status == store.ReservationCommitted {
		return true, nil
	}
	if !live(res, now) {
		return false, nil
	}
	if r.vouchers != nil {
		if err := r.vouchers.IncrementUsed(ctx, res.VoucherID, 1); err != nil {
			return false, err
		}
	}
	res.Status = store.ReservationCommitted
	r.reservations[reservationID] = res
	return true, nil
}

func (r *InMemoryReservationRepository) Release(ctx context.Context, reservationID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return false, nil
	}
	if res.Status == store.ReservationReleased {
		return true, nil
	}
	if res.Status == store.ReservationCommitted && r.vouchers != nil {
		if err := r.vouchers.IncrementUsed(ctx, res.VoucherID, -1); err != nil {
			return false, err
		}
	}
	res.Status = store.ReservationReleased
	r.reservations[reservationID] = res
	return true, nil
}

func (r *InMemoryReservationRepository) Bind(_ context.Context, reservationID, orderID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.reservations[reservationID]
	if !ok {
		return store.ErrReservationNotFound
	}
	if res.Status == store.ReservationReserved && res.BoundAt.IsZero() && res.ExpiresAt.After(now) {
		res.OrderID = orderID
		res.BoundAt = now
		r.reservations[reservationID] = res
		return nil
	}
	return store.BindOutcome(res, orderID)
}

func (r *InMemoryReservationRepository) Ping(_ context.Context) error { return nil }
