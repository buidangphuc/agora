package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// InMemoryReturnRepository
type InMemoryReturnRepository struct {
	mu               sync.RWMutex
	returns          map[string]store.OrderReturn
	autoApproveAfter time.Duration
	autoRefundAfter  time.Duration
	orderSource      store.OrderRepository
}

func NewInMemoryReturnRepository(opts ...store.ReturnRepoOption) *InMemoryReturnRepository {
	return &InMemoryReturnRepository{
		returns:          make(map[string]store.OrderReturn),
		autoApproveAfter: store.ResolveReturnAutoApproveAfter(opts...),
		autoRefundAfter:  store.ResolveReturnAutoRefundAfter(opts...),
	}
}

func (r *InMemoryReturnRepository) SetOrderSource(src store.OrderRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orderSource = src
}

func (r *InMemoryReturnRepository) paidOnline(ctx context.Context, orderID string) (paid, known bool) {
	if r.orderSource == nil {
		return false, false
	}
	o, err := r.orderSource.GetOrder(ctx, orderID)
	return err == nil && o.PaidAt != nil, err == nil
}

func (r *InMemoryReturnRepository) move(ctx context.Context, ret store.OrderReturn, to store.ReturnStatus) store.OrderReturn {
	ret.Status = to
	ret.UpdatedAt = time.Now()
	ret.StatusChangedAt = ret.UpdatedAt
	ret.AutoRefundAt = nil
	if paid, _ := r.paidOnline(ctx, ret.OrderID); paid && to == store.ReturnStatusApproved {
		ret.AutoRefundAt = store.StampAfter(ret.UpdatedAt, r.autoRefundAfter)
	}
	r.returns[ret.ID] = ret
	return ret
}

func (r *InMemoryReturnRepository) CreateReturn(_ context.Context, ret store.OrderReturn) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	store.PrepareReturn(&ret, r.autoApproveAfter)
	r.returns[ret.ID] = ret
	return ret, nil
}

func (r *InMemoryReturnRepository) CreateReturnCapped(_ context.Context, ret store.OrderReturn, orderTotal int64) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var taken int64
	for _, existing := range r.returns {
		if existing.OrderID == ret.OrderID && existing.Status != store.ReturnStatusRejected {
			taken += existing.RefundAmount
		}
	}
	amount, err := store.ReturnRemainder(ret.RefundAmount, orderTotal, taken)
	if err != nil {
		return store.OrderReturn{}, err
	}
	ret.RefundAmount = amount
	store.PrepareReturn(&ret, r.autoApproveAfter)
	r.returns[ret.ID] = ret
	return ret, nil
}

func (r *InMemoryReturnRepository) GetReturn(_ context.Context, id string) (store.OrderReturn, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	return ret, nil
}

func (r *InMemoryReturnRepository) GetReturnByOrderID(_ context.Context, orderID string) (store.OrderReturn, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, ret := range r.returns {
		if ret.OrderID == orderID {
			return ret, nil
		}
	}
	return store.OrderReturn{}, store.ErrReturnNotFound
}

func (r *InMemoryReturnRepository) filter(keep func(store.OrderReturn) bool) []store.OrderReturn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.OrderReturn
	for _, ret := range r.returns {
		if keep(ret) {
			res = append(res, ret)
		}
	}
	return res
}

func (r *InMemoryReturnRepository) ListReturnsByBuyer(_ context.Context, buyerID string) ([]store.OrderReturn, error) {
	return r.filter(func(ret store.OrderReturn) bool { return ret.BuyerID == buyerID }), nil
}

func (r *InMemoryReturnRepository) ListReturnsBySeller(_ context.Context, sellerID string) ([]store.OrderReturn, error) {
	return r.filter(func(ret store.OrderReturn) bool { return ret.SellerID == sellerID }), nil
}

func (r *InMemoryReturnRepository) ListReturnsByOrder(_ context.Context, orderID string) ([]store.OrderReturn, error) {
	res := r.filter(func(ret store.OrderReturn) bool { return ret.OrderID == orderID })
	sort.Slice(res, func(i, j int) bool {
		if !res[i].CreatedAt.Equal(res[j].CreatedAt) {
			return res[i].CreatedAt.After(res[j].CreatedAt)
		}
		return res[i].ID > res[j].ID
	})
	return res, nil
}

func (r *InMemoryReturnRepository) TransitionReturn(ctx context.Context, id string, from, to store.ReturnStatus) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	if ret.Status != from {
		return store.OrderReturn{}, store.ErrReturnStatusConflict
	}
	if to == store.ReturnStatusRefunded || to == store.ReturnStatusSettledOutside {
		if paid, known := r.paidOnline(ctx, ret.OrderID); known && paid != (to == store.ReturnStatusRefunded) {
			return store.OrderReturn{}, store.ErrReturnEndingNotAllowed
		}
	}
	return r.move(ctx, ret, to), nil
}

// ListAutoApprovable: PENDING returns with auto_approve_at <= now, oldest first.
func (r *InMemoryReturnRepository) ListAutoApprovable(_ context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	return r.due(store.ReturnStatusPending, now, limit, func(ret store.OrderReturn) *time.Time { return ret.AutoApproveAt }), nil
}

func (r *InMemoryReturnRepository) ListAutoRefundable(_ context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	return r.due(store.ReturnStatusApproved, now, limit, func(ret store.OrderReturn) *time.Time { return ret.AutoRefundAt }), nil
}

func (r *InMemoryReturnRepository) due(status store.ReturnStatus, now time.Time, limit int, deadline func(store.OrderReturn) *time.Time) []store.OrderReturn {
	res := r.filter(func(ret store.OrderReturn) bool {
		at := deadline(ret)
		return ret.Status == status && at != nil && !at.After(now)
	})
	sort.Slice(res, func(i, j int) bool {
		if a, b := deadline(res[i]), deadline(res[j]); !a.Equal(*b) {
			return a.Before(*b)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res
}

func (r *InMemoryReturnRepository) ReapproveReturn(ctx context.Context, id string, orderTotal int64) (store.OrderReturn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, store.ErrReturnNotFound
	}
	if ret.Status != store.ReturnStatusRejected {
		return store.OrderReturn{}, store.ErrReturnStatusConflict
	}
	var taken int64
	for _, existing := range r.returns {
		if existing.OrderID == ret.OrderID && existing.Status != store.ReturnStatusRejected {
			taken += existing.RefundAmount
		}
	}
	if _, err := store.ReturnRemainder(ret.RefundAmount, orderTotal, taken); err != nil {
		return store.OrderReturn{}, err
	}
	return r.move(ctx, ret, store.ReturnStatusApproved), nil
}
