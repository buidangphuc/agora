package fake

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (r *InMemoryOrderRepository) ShipOrder(_ context.Context, id string, allowedFrom []store.OrderStatus, s store.Shipment) (store.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s.TrackingCode != "" {
		for otherID, other := range r.orders {
			if otherID != id && other.TrackingNumber == s.TrackingCode {
				return store.Order{}, store.ErrDuplicateTrackingCode
			}
		}
	}
	return r.updateStatusLocked(id, store.OrderStatusShipped, allowedFrom, s.TrackingCode, store.ResolveStatusOptions())
}
