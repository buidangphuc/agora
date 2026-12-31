package storetest

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

// Sale is the batch of an online sale of amount without commission.
func Sale(orderID, sellerID string, amount int64) books.Batch {
	b, _ := books.Sale{OrderID: orderID, SellerID: sellerID, Money: amount}.Batch()
	return b
}

// Write stores the batches in one transaction.
func Write(ctx context.Context, pool *pgxpool.Pool, batches ...books.Batch) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, b := range batches {
		if _, err := books.Write(ctx, tx, b); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Released stores a sale of an order whose returns are closed.
func Released(ctx context.Context, pool *pgxpool.Pool, orderID, sellerID string, amount int64) error {
	if err := Write(ctx, pool, Sale(orderID, sellerID, amount)); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `INSERT INTO released_orders (order_id, seller_id, released_at) VALUES ($1, $2, now())`, orderID, sellerID)
	return err
}

// MemoryReleased is Released for the in-memory books.
func MemoryReleased(ledger *fake.InMemoryLedgerRepository, sellerID string, amount int64) error {
	orderID := uuid.NewString()
	if _, err := ledger.Book(Sale(orderID, sellerID, amount)); err != nil {
		return err
	}
	ledger.Release(orderID)
	return nil
}
