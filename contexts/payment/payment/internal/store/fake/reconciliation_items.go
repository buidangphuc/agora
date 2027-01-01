package fake

import (
	"context"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (c *InMemoryCorrections) ListOpenItems(context.Context, store.ItemFilter, store.ListPosition, int) ([]store.OpenItem, int64, error) {
	return nil, 0, nil
}
