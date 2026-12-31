package storetest

import (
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
