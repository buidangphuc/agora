package fake

import (
	"context"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (c *InMemoryCorrections) ListOpenDebts(context.Context, store.ListPosition, int) ([]store.OpenDebt, int64, error) {
	return nil, 0, nil
}

func (c *InMemoryCorrections) OpenDebtOf(context.Context, string) (store.SellerDebt, bool, error) {
	return store.SellerDebt{}, false, nil
}
