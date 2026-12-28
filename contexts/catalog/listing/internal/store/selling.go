package store

import (
	"context"
	"errors"
)

const ReasonShopNotActive = "shop_not_active"

var (
	ErrShopRequired   = errors.New("seller has no shop")
	ErrShopNotSelling = errors.New("seller may not sell")
)

type ShopCopies struct {
	*PostgresListingRepository
	writer  *PgTxWriter
	enqueue EnqueueFn
}

func NewShopCopies(repo *PostgresListingRepository, writer *PgTxWriter, enqueue EnqueueFn) *ShopCopies {
	return &ShopCopies{PostgresListingRepository: repo, writer: writer, enqueue: enqueue}
}

func (c *ShopCopies) ApplyShop(ctx context.Context, s Shop) error {
	return c.PostgresListingRepository.ApplyShop(ctx, s)
}
