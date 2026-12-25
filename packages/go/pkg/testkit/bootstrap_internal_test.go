package testkit

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestTheBootstrapRunsAgainOnALiveServer(t *testing.T) {
	ctx := context.Background()
	SharedPostgres(t)
	if err := bootstrap(ctx, "gadget"); err != nil {
		t.Fatal(err)
	}
	db := roleURLs("gadget", "gadget_db")
	owner, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(ctx) }()
	for _, sql := range []string{"CREATE TABLE kept (id int)", "INSERT INTO kept VALUES (1)", "INSERT INTO schema_migrations VALUES (3, false)"} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := adminExec("ALTER ROLE gadget_app PASSWORD 'other'"); err != nil {
		t.Fatal(err)
	}
	if conn, err := pgx.Connect(ctx, db.App); err == nil {
		_ = conn.Close(ctx)
		t.Fatal("the changed password was not in force")
	}

	if err := bootstrap(ctx, "gadget"); err != nil {
		t.Fatalf("second run: %v", err)
	}

	app, err := pgx.Connect(ctx, db.App)
	if err != nil {
		t.Fatalf("login after the second run: %v", err)
	}
	defer func() { _ = app.Close(ctx) }()
	var rows, version int
	if err := app.QueryRow(ctx, "SELECT count(*) FROM kept").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("rows = %d, %v, want 1", rows, err)
	}
	if err := owner.QueryRow(ctx, "SELECT version FROM schema_migrations").Scan(&version); err != nil || version != 3 {
		t.Errorf("version = %d, %v, want 3", version, err)
	}
}
