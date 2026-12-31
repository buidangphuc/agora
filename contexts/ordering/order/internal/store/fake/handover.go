package fake

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (r *InMemoryOrderRepository) ShipOrder(_ context.Context, id string, allowedFrom []store.OrderStatus, s store.Shipment) (store.Order, store.Shipment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ships.mu.Lock()
	defer r.ships.mu.Unlock()
	if r.ships.hasTrackingCodeLocked(s.TrackingCode) {
		return store.Order{}, store.Shipment{}, store.ErrDuplicateTrackingCode
	}
	o, err := r.updateStatusLocked(id, store.OrderStatusShipped, allowedFrom, s.TrackingCode, store.ResolveStatusOptions())
	if err != nil {
		return store.Order{}, store.Shipment{}, err
	}
	s.OrderID, s.BuyerID, s.SellerID = o.ID, o.BuyerID, o.SellerID
	return o, r.ships.insertLocked(s), nil
}
