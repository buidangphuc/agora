package store_test

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestMigrationsApplyUpDownUp(t *testing.T) {
	names, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "0001_init.down.sql,0001_init.up.sql,0002_account_email.down.sql,0002_account_email.up.sql,0003_password_reset_mail.down.sql,0003_password_reset_mail.up.sql,0004_login_throttle.down.sql,0004_login_throttle.up.sql,0005_phone_login.down.sql,0005_phone_login.up.sql,0006_address_units.down.sql,0006_address_units.up.sql" {
		t.Fatalf("migrations = %s", got)
	}
	_, pool := latestPools(t)
	tables := func() int {
		return intOf(t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'schema_migrations'`)
	}
	if got := tables(); got != 11 {
		t.Fatalf("tables after up = %d, want 11", got)
	}
	emailColumns := func() int {
		return intOf(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'users' AND column_name LIKE '%email%'`)
	}
	if got := emailColumns(); got != 3 {
		t.Fatalf("email columns after up = %d, want 3", got)
	}
	mailColumn := func() int {
		return intOf(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'password_reset_tokens' AND column_name = 'mail_id'`)
	}
	if got := mailColumn(); got != 1 {
		t.Fatalf("password_reset_tokens.mail_id after up = %d, want 1", got)
	}
	loginColumns := func() string {
		var names string
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(column_name, ',' ORDER BY column_name), '') FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'users' AND column_name IN ('phone', 'display_name', 'username')`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}
	if got := loginColumns(); got != "display_name,phone" {
		t.Fatalf("login columns after up = %s", got)
	}
	unitColumns := func() string {
		var names string
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(column_name, ',' ORDER BY column_name), '') FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'user_addresses' AND column_name IN ('province_code', 'ward_code', 'ward', 'district', 'city')`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}
	if got := unitColumns(); got != "province_code,ward_code" {
		t.Fatalf("unit columns after up = %s", got)
	}
	seedUser(t, pool, "u-kept", "'{buyer}'")
	execAll(t, pool, migrationSQL(t, "0006_address_units.down.sql"))
	if got := unitColumns(); got != "city,district,ward" {
		t.Fatalf("unit columns after down 0006 = %s", got)
	}
	execAll(t, pool, migrationSQL(t, "0005_phone_login.down.sql"))
	if got := loginColumns(); got != "username" {
		t.Fatalf("login columns after down 0005 = %s", got)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM users WHERE username = 'u-kept'`); n != 1 {
		t.Fatal("down 0005 did not fill the username")
	}
	execAll(t, pool, migrationSQL(t, "0004_login_throttle.down.sql"))
	if got := tables(); got != 10 {
		t.Fatalf("tables after down 0004 = %d, want 10", got)
	}
	execAll(t, pool, migrationSQL(t, "0003_password_reset_mail.down.sql"))
	if got := mailColumn(); got != 0 {
		t.Fatalf("password_reset_tokens.mail_id after down 0003 = %d, want 0", got)
	}
	execAll(t, pool, migrationSQL(t, "0002_account_email.down.sql"))
	if got := tables(); got != 9 || emailColumns() != 0 {
		t.Fatalf("after down 0002: tables %d, email columns %d, want 9 and 0", got, emailColumns())
	}
	execAll(t, pool, migrationSQL(t, "0001_init.down.sql"))
	if got := tables(); got != 0 {
		t.Fatalf("tables after down = %d, want 0", got)
	}
	execAll(t, pool, migrationSQL(t, "0001_init.up.sql"))
	execAll(t, pool, migrationSQL(t, "0002_account_email.up.sql"))
	execAll(t, pool, migrationSQL(t, "0003_password_reset_mail.up.sql"))
	execAll(t, pool, migrationSQL(t, "0004_login_throttle.up.sql"))
	execAll(t, pool, migrationSQL(t, "0005_phone_login.up.sql"))
	execAll(t, pool, migrationSQL(t, "0006_address_units.up.sql"))
	if got := tables(); got != 11 {
		t.Fatalf("tables after the second up = %d, want 11", got)
	}
}

func columnsOf(t *testing.T, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var cols string
	if err := pool.QueryRow(context.Background(), `SELECT string_agg(concat_ws(' ', column_name, data_type, is_nullable, replace(column_default, $1, 'outbox')), E'\n' ORDER BY column_name)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1`, table).Scan(&cols); err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return cols
}

// Scenario: The outbox table has the SDK shape
func TestOutboxTableMatchesSDKSchema(t *testing.T) {
	const reference = "sdk_reference_events"
	_, pool := latestPools(t)
	ddl, err := outbox.SchemaSQL(reference)
	if err != nil {
		t.Fatal(err)
	}
	execAll(t, pool, ddl)
	if got, want := columnsOf(t, pool, outboxTable), columnsOf(t, pool, reference); got != want {
		t.Errorf("outbox columns differ from the SDK schema:\n got %s\nwant %s", got, want)
	}
	for _, suffix := range []string{"_status_idx", "_agg_idx", "_pending_idx"} {
		const q = `SELECT coalesce(max(replace(indexdef, $1, 'outbox')), '') FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1 || $2`
		var got, want string
		if err := pool.QueryRow(context.Background(), q, outboxTable, suffix).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(context.Background(), q, reference, suffix).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got != want || got == "" {
			t.Errorf("index %s = %q, want %q", suffix, got, want)
		}
	}
}
