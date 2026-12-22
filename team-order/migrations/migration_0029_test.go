package migrations_test

import "testing"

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
