package store_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const openOrderIndex = "payment_transactions_open_order_uidx"

func migration0020Files(t *testing.T) (up, down string) {
	t.Helper()
	ups := migrationFiles(t, 20, 20)
	if len(ups) != 1 {
		t.Fatalf("expected exactly one 0020 up migration, found %d", len(ups))
	}
	return ups[0], strings.TrimSuffix(ups[0], ".up.sql") + ".down.sql"
}

func pool0020(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedPool(t)
	up, _ := migration0020Files(t)
	applyReset(t, pool, up)
	return pool
}

func insertTx(pool *pgxpool.Pool, id, orderID string, status int) error {
	refunded := map[int]int{4: 1000, 5: 500}[status]
	_, err := pool.Exec(context.Background(), `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status, refunded_amount) VALUES ($1, $2, 'b', 1000, $3, $4)`, id, orderID, status, refunded)
	return err
}

func TestMigration0020_StoreRefusesSecondOpenTransactionForOneOrder(t *testing.T) {
	pool := pool0020(t)
	if err := insertTx(pool, "first", "o-1", 1); err != nil {
		t.Fatalf("first transaction refused: %v", err)
	}
	for _, status := range []int{1, 2, 3, 4, 5} {
		err := insertTx(pool, fmt.Sprintf("dup-%d", status), "o-1", status)
		if got := pgCode(err); got != "23505" {
			t.Fatalf("second open transaction with status %d: want SQLSTATE 23505, got %v", status, err)
		}
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM payment_transactions WHERE order_id = 'o-1'`); n != 1 {
		t.Fatalf("order o-1 holds %d transactions, want 1", n)
	}
}

func TestMigration0020_CancelledTransactionDoesNotBlockANewOne(t *testing.T) {
	pool := pool0020(t)
	if err := insertTx(pool, "cancelled-1", "o-2", 6); err != nil {
		t.Fatalf("cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "cancelled-2", "o-2", 6); err != nil {
		t.Fatalf("second cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "open", "o-2", 1); err != nil {
		t.Fatalf("new transaction blocked by a cancelled one: %v", err)
	}
}

func TestMigration0020_IndexAppliesUpDownUp(t *testing.T) {
	pool := migratedPool(t)
	if err := insertTx(pool, "a", "o-3", 1); err != nil {
		t.Fatal(err)
	}
	if err := insertTx(pool, "b", "o-3", 6); err != nil {
		t.Fatal(err)
	}
	up, down := migration0020Files(t)
	for _, f := range []string{up, down} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.TrimSpace(string(raw))
		if !strings.Contains(body, "CONCURRENTLY") || strings.Count(body, ";") != 1 {
			t.Fatalf("%s must be one CONCURRENTLY statement, got %q", f, body)
		}
	}
	exists := func() bool {
		return scalar[bool](t, pool, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)`, openOrderIndex)
	}
	for i := 1; i <= 2; i++ {
		applyReset(t, pool, up)
		if !exists() {
			t.Fatalf("index missing after up #%d", i)
		}
		applyReset(t, pool, down)
		if exists() {
			t.Fatalf("index still present after down #%d", i)
		}
	}
	applyReset(t, pool, up)
	if !exists() {
		t.Fatal("index missing after the final up")
	}
}
