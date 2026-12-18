package migrations_test

import (
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/migrate"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-order/migrations"
)

const (
	voucherSettleUp   = "0027_order_voucher_settle_state.up.sql"
	voucherSettleDown = "0027_order_voucher_settle_state.down.sql"
)

func newMigDB0027(t *testing.T) *mdb {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	before := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() >= "0027" {
			continue
		}
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		before[e.Name()] = &fstest.MapFile{Data: b}
	}
	if err := migrate.Up(t.Context(), dsn, before); err != nil {
		t.Fatalf("migrate to 0026: %v", err)
	}
	return &mdb{t: t, ctx: t.Context(), pool: pool}
}

func (m *mdb) runFile(name string) {
	m.t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		m.t.Fatalf("read %s: %v", name, err)
	}
	if _, err := m.pool.Exec(m.ctx, string(b)); err != nil {
		m.t.Fatalf("apply %s: %v", name, err)
	}
}

func TestVoucherSettleStateMigrationUpAndDown(t *testing.T) {
	m := newMigDB0027(t)
	m.order("o-old", stCompleted, mCOD, false)

	m.runFile(voucherSettleUp)
	m.runFile(voucherSettleUp)

	if n := m.count(`SELECT count(*) FROM orders WHERE voucher_settle_state = 0`); n != 1 {
		t.Fatalf("orders read as state 0 after up = %d, want 1", n)
	}
	if n := m.count(`SELECT count(*) FROM pg_indexes WHERE indexname = 'orders_voucher_unsettled_idx' AND indexdef LIKE '%voucher_settle_state <> 0%'`); n != 1 {
		t.Fatalf("partial index present = %d, want 1", n)
	}

	m.runFile(voucherSettleDown)
	m.runFile(voucherSettleDown)

	if n := m.count(`SELECT count(*) FROM information_schema.columns WHERE table_name = 'orders' AND column_name = 'voucher_settle_state' AND table_schema = current_schema()`); n != 0 {
		t.Fatalf("column present after down = %d, want 0", n)
	}
	if n := m.count(`SELECT count(*) FROM pg_indexes WHERE indexname = 'orders_voucher_unsettled_idx'`); n != 0 {
		t.Fatalf("index present after down = %d, want 0", n)
	}
}
