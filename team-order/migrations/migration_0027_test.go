package migrations_test

import (
	"io/fs"
	"os"
	"strings"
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
	unsettledIdxUp    = "0028_orders_voucher_unsettled_idx.up.sql"
	unsettledIdxDown  = "0028_orders_voucher_unsettled_idx.down.sql"
)

func newMigDB0027(t *testing.T) *mdb {
	t.Helper()
	return newMigDBBefore(t, "0027")
}

func newMigDBBefore(t *testing.T, version string) *mdb {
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
		if e.Name() >= version {
			continue
		}
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		before[e.Name()] = &fstest.MapFile{Data: b}
	}
	if err := migrate.Up(t.Context(), dsn, before); err != nil {
		t.Fatalf("migrate before %s: %v", version, err)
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
	m.exec(`INSERT INTO order_sagas (id, buyer_id, status, created_at, updated_at) VALUES ('s-old', 'b', 1, now(), now())`)

	m.runFile(voucherSettleUp)
	m.runFile(voucherSettleUp)

	if n := m.count(`SELECT count(*) FROM orders WHERE voucher_settle_state = 0`); n != 1 {
		t.Fatalf("orders read as state 0 after up = %d, want 1", n)
	}
	if n := m.count(`SELECT count(*) FROM order_sagas WHERE voucher_holds = '{}'`); n != 1 {
		t.Fatalf("sagas with no recorded holds after up = %d, want 1", n)
	}

	m.runFile(voucherSettleDown)
	m.runFile(voucherSettleDown)

	for _, c := range []struct{ table, column string }{{"orders", "voucher_settle_state"}, {"order_sagas", "voucher_holds"}} {
		if n := m.count(`SELECT count(*) FROM information_schema.columns WHERE table_name = $1 AND column_name = $2 AND table_schema = current_schema()`, c.table, c.column); n != 0 {
			t.Fatalf("%s.%s present after down = %d, want 0", c.table, c.column, n)
		}
	}
}

func TestVoucherUnsettledIndexMigrationIsOneConcurrentStatement(t *testing.T) {
	m := newMigDBBefore(t, "0028")
	for _, f := range []string{unsettledIdxUp, unsettledIdxDown} {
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
		return m.count(`SELECT count(*) FROM pg_indexes WHERE indexname = 'orders_voucher_unsettled_idx' AND schemaname = current_schema() AND indexdef LIKE '%voucher_settle_state <> 0%'`) == 1
	}
	for i := 1; i <= 2; i++ {
		m.runFile(unsettledIdxUp)
		if !exists() {
			t.Fatalf("partial index missing after up #%d", i)
		}
		m.runFile(unsettledIdxDown)
		if exists() {
			t.Fatalf("index still present after down #%d", i)
		}
	}
}
