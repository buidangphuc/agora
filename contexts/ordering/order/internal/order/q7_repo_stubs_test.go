package order_test

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (m *mockOrderServiceRepo) HasCompletedOrder(_ context.Context, buyerID string) (bool, error) {
	for _, o := range m.orders {
		if o.BuyerID == buyerID && o.Status == store.OrderStatusCompleted {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockOrderServiceRepo) HasMoneyPurchase(_ context.Context, buyerID string) (bool, error) {
	for _, o := range m.orders {
		if o.BuyerID == buyerID && o.Status == store.OrderStatusCompleted && o.TotalAmount > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (r *fakeOrderRepo) HasCompletedOrder(context.Context, string) (bool, error) {
	return false, nil
}

func (r *fakeOrderRepo) HasMoneyPurchase(context.Context, string) (bool, error) {
	return false, nil
}

func (m *mockOrderServiceRepo) ListCancellableOfBannedSellers(context.Context, int) ([]store.Order, error) {
	return nil, nil
}

func (r *fakeOrderRepo) ListCancellableOfBannedSellers(context.Context, int) ([]store.Order, error) {
	return nil, nil
}
