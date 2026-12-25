package testkit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const widgetsSQL = `CREATE TABLE widgets (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL);`

func migrationFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "widget")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, sql := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func connect(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func refused(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	_, err := conn.Exec(context.Background(), sql)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("%s: err = %v, want SQLSTATE 42501", sql, err)
	}
}

func TestMigrationsRunAsTheOwnerRole(t *testing.T) {
	db := testkit.MigratedFrom(t, migrationFolder(t, map[string]string{"0001_init.up.sql": widgetsSQL}))
	var tables, foreign int
	if err := connect(t, db.Owner).QueryRow(context.Background(),
		"SELECT count(*), count(*) FILTER (WHERE tableowner <> 'widget_owner') FROM pg_tables WHERE schemaname = 'public'").Scan(&tables, &foreign); err != nil {
		t.Fatal(err)
	}
	if tables != 2 || foreign != 0 {
		t.Fatalf("tables = %d, of another owner = %d, want 2 and 0", tables, foreign)
	}
}

func TestTheServiceRoleWritesRowsOnly(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedFrom(t, migrationFolder(t, map[string]string{"0001_init.up.sql": widgetsSQL}))
	app := connect(t, db.App)
	for _, sql := range []string{
		"INSERT INTO widgets (name) VALUES ('a')", "UPDATE widgets SET name = 'b'", "SELECT * FROM widgets", "DELETE FROM widgets",
	} {
		if _, err := app.Exec(ctx, sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	for _, sql := range []string{
		"DROP TABLE widgets", "CREATE TABLE extra (id int)", "TRUNCATE widgets", "ALTER TABLE widgets ADD COLUMN x int",
		"UPDATE schema_migrations SET dirty = true", "INSERT INTO schema_migrations VALUES (9, false)", "DELETE FROM schema_migrations",
		"SELECT * FROM schema_migrations", "SET ROLE widget_owner",
	} {
		refused(t, app, sql)
	}
}

func TestEachTestGetsItsOwnDatabase(t *testing.T) {
	ctx := context.Background()
	dir := migrationFolder(t, map[string]string{"0001_init.up.sql": widgetsSQL})
	first, second := testkit.MigratedFrom(t, dir), testkit.MigratedFrom(t, dir)
	if _, err := connect(t, first.App).Exec(ctx, "INSERT INTO widgets (name) VALUES ('a')"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := connect(t, second.App).QueryRow(ctx, "SELECT count(*) FROM widgets").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows in the second database = %d, %v, want 0", rows, err)
	}
}

func TestTheUnitIsFoundFromTheWorkingDirectory(t *testing.T) {
	t.Chdir("../../../../contexts/audit/audit/internal")
	var empty bool
	if err := connect(t, testkit.EmptyDB(t).Owner).QueryRow(context.Background(),
		"SELECT current_user = 'audit_owner' AND NOT EXISTS (SELECT FROM schema_migrations)").Scan(&empty); err != nil || !empty {
		t.Fatalf("EmptyDB is the empty database of the unit = %v, %v", empty, err)
	}
}

func TestTheReadOnlyRoleOfEvalReadsOnlyItsViews(t *testing.T) {
	ctx := context.Background()
	t.Chdir("../../../../contexts/ai/eval")
	db := testkit.EmptyDB(t)
	owner := connect(t, db.Owner)
	for _, sql := range []string{
		"CREATE TABLE eval_rows (id int)", "INSERT INTO eval_rows VALUES (1)", "CREATE VIEW eval_dash.totals AS SELECT count(*) AS n FROM eval_rows",
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	reader := connect(t, db.As("eval_ro", "eval_ro_local"))
	var n int
	if err := reader.QueryRow(ctx, "SELECT n FROM eval_dash.totals").Scan(&n); err != nil || n != 1 {
		t.Fatalf("eval_ro reads the view = %d, %v, want 1", n, err)
	}
	for _, sql := range []string{"SELECT * FROM eval_rows", "INSERT INTO eval_rows VALUES (2)", "CREATE TABLE eval_dash.x (id int)", "CREATE TABLE x (id int)"} {
		refused(t, reader, sql)
	}
	refused(t, connect(t, db.App), "SELECT n FROM eval_dash.totals")
}
