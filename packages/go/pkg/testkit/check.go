package testkit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
)

const (
	permissionDenied = "42501"
	ownSchema        = `n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'`
)

func CheckMigrations(t testing.TB) {
	t.Helper()
	if err := checkMigrations(t, UnitMigrations(t)); err != nil {
		t.Fatal(err)
	}
}

func checkMigrations(t testing.TB, dir string) error {
	t.Helper()
	ctx, unit := context.Background(), filepath.Base(dir)
	db := emptyDB(t, unit)
	if err := migrate.Up(ctx, db.Owner, os.DirFS(dir)); err != nil {
		return fmt.Errorf("first run: %w", err)
	}
	owner, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		return err
	}
	defer func() { _ = owner.Close(ctx) }()
	app, err := pgx.Connect(ctx, db.App)
	if err != nil {
		return err
	}
	defer func() { _ = app.Close(ctx) }()

	applied, err := migrationVersion(ctx, owner)
	if err != nil {
		return err
	}
	if err := migrate.Up(ctx, db.Owner, os.DirFS(dir)); err != nil {
		return fmt.Errorf("second run: %w", err)
	}
	again, err := migrationVersion(ctx, owner)
	if err != nil {
		return fmt.Errorf("after the second run: %w", err)
	}
	if again != applied {
		return fmt.Errorf("version after the second run = %d, want %d", again, applied)
	}
	if err := checkRights(ctx, owner, app, unit); err != nil {
		return err
	}

	if _, err := owner.Exec(ctx, "UPDATE schema_migrations SET dirty = true"); err != nil {
		return err
	}
	if err := migrate.Up(ctx, db.Owner, os.DirFS(dir)); err == nil {
		return errors.New("a dirty database was migrated")
	}
	return nil
}

func migrationVersion(ctx context.Context, conn *pgx.Conn) (version int, err error) {
	var dirty bool
	if err := conn.QueryRow(ctx, "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty); err != nil {
		return 0, fmt.Errorf("read the version: %w", err)
	}
	if dirty {
		return version, fmt.Errorf("version %d is dirty", version)
	}
	return version, nil
}

func checkRights(ctx context.Context, owner, app *pgx.Conn, unit string) error {
	role := unit + "_app"
	tables, err := names(ctx, owner, "SELECT quote_ident(tablename) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations' ORDER BY 1")
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		return errors.New("the migrations create no table")
	}
	lacking, err := names(ctx, owner, `SELECT c.oid::regclass::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE `+ownSchema+` AND c.relkind IN ('r', 'p', 'S') AND c.oid <> 'public.schema_migrations'::regclass
		AND NOT (has_schema_privilege($1, n.oid, 'USAGE') AND CASE c.relkind WHEN 'S' THEN has_sequence_privilege($1, c.oid, 'USAGE')
			ELSE has_table_privilege($1, c.oid, 'SELECT') AND has_table_privilege($1, c.oid, 'INSERT')
				AND has_table_privilege($1, c.oid, 'UPDATE') AND has_table_privilege($1, c.oid, 'DELETE') END)`, role)
	if err != nil {
		return err
	}
	excess, err := names(ctx, owner, `SELECT 'schema ' || quote_ident(n.nspname) FROM pg_namespace n
		WHERE `+ownSchema+` AND has_schema_privilege($1, n.oid, 'CREATE')
		UNION ALL SELECT 'table ' || c.oid::regclass FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE `+ownSchema+` AND c.relkind IN ('r', 'p') AND (has_table_privilege($1, c.oid, 'TRUNCATE, REFERENCES, TRIGGER')
			OR c.oid = 'public.schema_migrations'::regclass AND (has_table_privilege($1, c.oid, 'DELETE')
				OR has_any_column_privilege($1, c.oid, 'SELECT, INSERT, UPDATE, REFERENCES')))`, role)
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range lacking {
		errs = append(errs, fmt.Errorf("%s lacks rights on %s", role, name))
	}
	for _, name := range excess {
		errs = append(errs, fmt.Errorf("%s has too many rights on %s", role, name))
	}
	for _, sql := range []string{
		"CREATE SCHEMA testkit_probe",
		"CREATE TABLE testkit_probe (id int)",
		"DROP TABLE " + tables[0] + " CASCADE",
		"ALTER TABLE " + tables[0] + " ADD COLUMN testkit_probe int",
		"SELECT * FROM schema_migrations",
		"INSERT INTO schema_migrations VALUES (0, false)",
		"UPDATE schema_migrations SET dirty = true",
		"DELETE FROM schema_migrations",
		"TRUNCATE schema_migrations",
	} {
		errs = append(errs, mustRefuse(ctx, app, role, sql))
	}
	return errors.Join(errs...)
}

func mustRefuse(ctx context.Context, conn *pgx.Conn, role, sql string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, sql); err == nil {
		return fmt.Errorf("%s may run %q, want it refused", role, sql)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == permissionDenied {
		return nil
	}
	return fmt.Errorf("%s ran %q: %w, want SQLSTATE %s", role, sql, err, permissionDenied)
}

func names(ctx context.Context, conn *pgx.Conn, sql string, args ...any) ([]string, error) {
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
