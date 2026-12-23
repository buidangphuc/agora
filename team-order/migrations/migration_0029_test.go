package migrations_test

import (
	"os"
	"strings"
	"testing"
)

func (m *mdb) columnCount(table, column string) int {
	m.t.Helper()
	return m.count(`SELECT count(*) FROM information_schema.columns WHERE table_name = $1 AND column_name = $2 AND table_schema = current_schema()`, table, column)
}

func TestSagaFlashHoldsMigrationUpAndDown(t *testing.T) {
	m := newMigDBBefore(t, "0029")
	m.exec(`INSERT INTO order_sagas (id, buyer_id, status, created_at, updated_at) VALUES ('s-old', 'b', 1, now(), now())`)

	m.runFile("0029_order_saga_flash_holds.up.sql")
	m.runFile("0029_order_saga_flash_holds.up.sql")
	if n := m.count(`SELECT count(*) FROM order_sagas WHERE flash_holds = '{}'`); n != 1 {
		t.Fatalf("sagas with no recorded flash holds after up = %d, want 1", n)
	}

	m.runFile("0029_order_saga_flash_holds.down.sql")
	m.runFile("0029_order_saga_flash_holds.down.sql")
	if n := m.columnCount("order_sagas", "flash_holds"); n != 0 {
		t.Fatalf("flash_holds present after down = %d, want 0", n)
	}
}

func TestFlashReleaseOwedMigrationsUpAndDown(t *testing.T) {
	m := newMigDBBefore(t, "0030")
	m.order("o-old", stCancelled, mCOD, false)

	m.runFile("0030_order_flash_release_owed.up.sql")
	m.runFile("0030_order_flash_release_owed.up.sql")
	if n := m.count(`SELECT count(*) FROM orders WHERE NOT flash_release_owed`); n != 1 {
		t.Fatalf("an order cancelled before the migration owes nothing: %d, want 1", n)
	}

	const up, down = "0031_orders_flash_release_owed_idx.up.sql", "0031_orders_flash_release_owed_idx.down.sql"
	for _, f := range []string{up, down} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if body := string(raw); !strings.Contains(body, "CONCURRENTLY") || strings.Count(body, ";") != 1 {
			t.Fatalf("%s must be one CONCURRENTLY statement, got %q", f, body)
		}
	}
	index := `SELECT count(*) FROM pg_indexes WHERE indexname = 'orders_flash_release_owed_idx' AND schemaname = current_schema()`
	m.runFile(up)
	if m.count(index) != 1 {
		t.Fatal("partial index missing after up")
	}
	m.runFile(down)
	if m.count(index) != 0 {
		t.Fatal("index still present after down")
	}

	m.runFile("0030_order_flash_release_owed.down.sql")
	m.runFile("0030_order_flash_release_owed.down.sql")
	if n := m.columnCount("orders", "flash_release_owed"); n != 0 {
		t.Fatalf("flash_release_owed present after down = %d, want 0", n)
	}
}

func TestOrderFlashHeldMigrationUpAndDown(t *testing.T) {
	m := newMigDBBefore(t, "0033")
	m.order("o-old", stPaid, mCOD, false)

	m.runFile("0033_order_flash_held.up.sql")
	m.runFile("0033_order_flash_held.up.sql")
	if n := m.count(`SELECT count(*) FROM orders WHERE flash_held IS NULL`); n != 1 {
		t.Fatalf("it is not known whether an earlier order took a flash hold: %d NULL, want 1", n)
	}

	m.runFile("0033_order_flash_held.down.sql")
	m.runFile("0033_order_flash_held.down.sql")
	if n := m.columnCount("orders", "flash_held"); n != 0 {
		t.Fatalf("flash_held present after down = %d, want 0", n)
	}
}

func TestShipmentTrackingCodeOptionalMigrationUpAndDown(t *testing.T) {
	m := newMigDBBefore(t, "0032")
	insert := func(id, code string) error {
		_, err := m.pool.Exec(m.ctx, `INSERT INTO shipments (id, order_id, carrier, tracking_code) VALUES ($1, 'o1', 'SPX', NULLIF($2, ''))`, id, code)
		return err
	}
	m.order("o1", stPaid, mCOD, true)
	m.exec(`UPDATE orders SET status = 3 WHERE id = 'o1'`)
	if err := insert("s-old", "TRK"); err != nil {
		t.Fatal(err)
	}

	m.runFile("0032_shipment_tracking_code_optional.up.sql")
	if n := m.count(`SELECT count(*) FROM shipments`); n != 1 {
		t.Fatalf("shipments after up = %d, want 1: a shipped order is not backfilled", n)
	}
	for _, id := range []string{"s-1", "s-2"} {
		if err := insert(id, ""); err != nil {
			t.Fatalf("%s without a tracking code: %v", id, err)
		}
	}
	if err := insert("s-dup", "TRK"); err == nil {
		t.Fatal("a present tracking code must stay unique")
	}

	m.runFile("0032_shipment_tracking_code_optional.down.sql")
	if n := m.count(`SELECT count(*) FROM shipments WHERE tracking_code IS NULL`); n != 0 {
		t.Fatalf("NULL tracking codes after down = %d, want 0", n)
	}
	if err := insert("s-3", ""); err == nil {
		t.Fatal("tracking_code must be required again after down")
	}
}
