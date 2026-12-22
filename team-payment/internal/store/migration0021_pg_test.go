package store_test

import (
	"os"
	"strings"
	"testing"
)

const payoutKeyIndex = "uq_payout_requests_seller_key"

func payoutKeyMigrationFiles(t *testing.T) (indexUp, indexDown string) {
	t.Helper()
	ups := migrationFiles(t, 23, 23)
	if len(ups) != 1 {
		t.Fatalf("expected exactly one 0023 up migration, found %d", len(ups))
	}
	return ups[0], strings.TrimSuffix(ups[0], ".up.sql") + ".down.sql"
}

func TestMigration0021_PayoutKeyIndexIsItsOwnConcurrentStatement(t *testing.T) {
	up, down := payoutKeyMigrationFiles(t)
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
	for _, f := range migrationFiles(t, 21, 21) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToUpper(string(raw)), "INDEX") {
			t.Fatalf("%s builds an index inside a multi-statement file", f)
		}
	}
}

func TestMigration0021_PayoutKeyIsUniquePerSellerAndAppliesUpDownUp(t *testing.T) {
	pool := migratedPool(t)
	applyMigrations(t, pool, 21, 21)
	up, down := payoutKeyMigrationFiles(t)
	exists := func() bool {
		return scalar[bool](t, pool, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)`, payoutKeyIndex)
	}
	insert := func(id, seller string, key any) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, idempotency_key)
			VALUES ($1, $2, 1, 'VCB', '1', 'A', 1, $3)`, id, seller, key)
		return err
	}
	for i := 1; i <= 2; i++ {
		applyReset(t, pool, up)
		if !exists() {
			t.Fatalf("index missing after up #%d", i)
		}
		if err := insert("a", "sa", "k"); err != nil {
			t.Fatal(err)
		}
		if got := pgCode(insert("dup", "sa", "k")); got != "23505" {
			t.Fatalf("same seller and key: want 23505, got %q", got)
		}
		if err := insert("b", "sb", "k"); err != nil {
			t.Fatalf("same key for another seller refused: %v", err)
		}
		if err := insert("n1", "sa", nil); err != nil {
			t.Fatalf("legacy row without a key refused: %v", err)
		}
		if err := insert("n2", "sa", nil); err != nil {
			t.Fatalf("second legacy row without a key refused: %v", err)
		}
		mustExec(t, pool, `DELETE FROM payout_requests`)
		applyReset(t, pool, down)
		if exists() {
			t.Fatalf("index still present after down #%d", i)
		}
	}
}
