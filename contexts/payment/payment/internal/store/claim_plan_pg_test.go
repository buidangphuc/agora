package store_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

type sqlRecorder struct {
	mu  sync.Mutex
	sql []string
}

func (r *sqlRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sql = append(r.sql, data.SQL)
	return ctx
}

func (r *sqlRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func genericPlan(t *testing.T, pool *pgxpool.Pool, sql string) string {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	results, err := conn.Conn().PgConn().Exec(ctx,
		"SET plan_cache_mode = force_generic_plan; EXPLAIN (GENERIC_PLAN) "+sql).ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[len(results)-1].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	return plan.String()
}

func TestTheClaimsReadOnlyTheOpenRows(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, status, received_at, next_try_at)
		SELECT 'mock', n::text, 'a', 1000, CASE WHEN n % 1000 = 0 THEN 'RECEIVED' ELSE 'DONE' END, now(), now()
		FROM generate_series(1, 100000) n`)
	mustExec(t, owner, `INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, status, next_try_at)
		SELECT 'r' || n, 'mock', n::text, 1000, CASE WHEN n % 1000 = 0 THEN 'REQUESTED' WHEN n % 1000 = 1 THEN 'SENT' ELSE 'SUCCEEDED' END,
			now() - interval '1 hour' FROM generate_series(1, 100000) n`)
	mustExec(t, owner, `ANALYZE provider_receipts, provider_refunds`)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	attempts := store.NewPgAttemptStore(pool, newOutbox(t, pool), events.UndoAnswerRow, storetest.Money(pool))
	for name, claim := range map[string]func() error{
		"provider_refunds": func() error {
			_, err := attempts.ClaimProviderRefund(ctx, time.Now(), time.Now().Add(time.Minute))
			return err
		},
		"provider_receipts": func() error {
			_, err := attempts.ClaimReceipts(ctx, time.Now().Add(time.Second), time.Now().Add(time.Minute), 10)
			return err
		},
	} {
		recorder.sql = nil
		if err := claim(); err != nil {
			t.Fatal(err)
		}
		plan := genericPlan(t, pool, recorder.sql[0])
		t.Logf("%s:\n%s", name, plan)
		if strings.Contains(plan, "Seq Scan on "+name) {
			t.Errorf("the claim of %s reads the whole table:\n%s", name, plan)
		}
	}
}

func TestTheTransfersOfAnOrderAreFoundByItsUndos(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `INSERT INTO payment_undos (undo_id, order_id, seller_id, seq, kind, channel, borne_by, before_value, asked_value,
			goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid, goods_undone,
			all_goods_undone, state, code, decided_at)
		SELECT 'u' || n, 'o' || n, 's', 1, 'goodwill', 'seller_cash', 'seller', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false, 'refused', 'invalid_undo', now()
		FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at) SELECT 'mock', 'r' || n, 'a' || n, 1, now(), now() FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `INSERT INTO unmatched_money (id, provider, provider_txn_id, amount, reason) SELECT 'm' || n, 'mock', 'r' || n, 1, 'UNKNOWN_ATTEMPT' FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `ANALYZE payment_undos, unmatched_money`)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	attempts := store.NewPgAttemptStore(pool, newOutbox(t, pool), events.UndoAnswerRow, storetest.Money(pool))
	if _, _, err := attempts.ListProviderRefunds(ctx, store.ProviderRefundFilter{OrderID: "o7"}, 20); err != nil {
		t.Fatal(err)
	}
	for _, sql := range recorder.sql {
		plan := genericPlan(t, pool, sql)
		for _, index := range []string{"payment_undos_order_idx", "unmatched_money_transaction_idx"} {
			if !strings.Contains(plan, index) {
				t.Errorf("the filter by order does not read %s:\n%s", index, plan)
			}
		}
	}
}
