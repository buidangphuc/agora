package storetest

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// PostgresLedger is the settlement ledger of the service on pool.
func PostgresLedger(pool *pgxpool.Pool) *store.PostgresSettlementLedger {
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		panic(err)
	}
	return store.NewPostgresSettlementLedger(pool, ob, events.UndoAnswerRow)
}

// Receipt records that the money of a paid payment was received, as settling an attempt does.
func Receipt(ctx context.Context, pool *pgxpool.Pool, tx store.PaymentTransaction) error {
	if _, err := pool.Exec(ctx, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', $1, 'a', $2, now(), now())`, "txn-"+tx.ID, tx.Amount); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = $1 WHERE id = $2`,
		"txn-"+tx.ID, tx.ID)
	return err
}
