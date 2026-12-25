package fake

import (
	"context"
	"sort"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (r *InMemoryOrderRepository) isLateShipment(o store.Order, now time.Time) bool {
	cash := o.PaymentMethod == store.CodPaymentMethod || o.PaymentMethod == 0
	unshipped := o.Status == store.OrderStatusPaid || (o.Status == store.OrderStatusPending && cash)
	return unshipped && o.ShipBy != nil && o.ShipBy.Before(now) && o.ShipReminderSentAt == nil && !r.bans[o.SellerID].banned
}

func (r *InMemoryOrderRepository) FindLateShipments(_ context.Context, now time.Time, limit int) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var res []store.Order
	for _, o := range r.orders {
		if r.isLateShipment(o, now) {
			res = append(res, o)
		}
	}
	sort.Slice(res, func(i, j int) bool {
		if !res[i].ShipBy.Equal(*res[j].ShipBy) {
			return res[i].ShipBy.Before(*res[j].ShipBy)
		}
		return res[i].ID < res[j].ID
	})
	if limit > 0 && len(res) > limit {
		res = res[:limit]
	}
	return res, nil
}

func (r *InMemoryOrderRepository) MarkShipReminderSent(_ context.Context, id string, now time.Time) (store.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	if !r.isLateShipment(o, now) {
		return store.Order{}, store.ErrStatusConflict
	}
	o.ShipReminderSentAt = &now
	r.orders[id] = o
	return o, nil
}
