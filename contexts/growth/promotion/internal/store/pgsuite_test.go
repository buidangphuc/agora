package store_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const outboxTable = "promotion_outbox"

const (
	voucherChanged   = "platform.promotion.v1.VoucherChanged"
	flashSaleChanged = "platform.promotion.v1.FlashSaleChanged"
)

func openPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPool(t, testkit.MigratedDB(t).App)
}

func newOutbox(t *testing.T, pool *pgxpool.Pool) *outbox.Store {
	t.Helper()
	ob, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	return ob
}

func voucherEvent(v store.Voucher) (outbox.Row, error) {
	return outbox.Row{
		EventID:       "ev-voucher-" + v.ID,
		AggregateType: "voucher",
		AggregateID:   v.ID,
		EventType:     voucherChanged,
		Payload:       []byte("voucher-payload"),
		Topic:         "promotion.events",
	}, nil
}

func campaignEvent(c store.FlashSaleCampaign) (outbox.Row, error) {
	return outbox.Row{
		EventID:       "ev-campaign-" + c.ID,
		AggregateType: "flash_sale",
		AggregateID:   c.ID,
		EventType:     flashSaleChanged,
		Payload:       []byte("campaign-payload"),
		Topic:         "promotion.events",
	}, nil
}

func outboxCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+outboxTable).Scan(&n); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	return n
}
