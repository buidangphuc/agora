package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres tests for the user status columns. Run against a
// Postgres container from testkit.

var statusColumns = []string{"status", "status_reason", "status_until", "status_changed_at"}

func statusColumnCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(), `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name='users'
		AND column_name IN ('status','status_reason','status_until','status_changed_at')`).Scan(&n)
	if err != nil {
		t.Fatalf("columns: %v", err)
	}
	return n
}

func statusIndexCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename='users' AND indexdef LIKE '%(status)%'`).Scan(&n)
	if err != nil {
		t.Fatalf("indexes: %v", err)
	}
	return n
}

// statusPool returns a migrated database seeded with users written without a status.
func statusPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := latestPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash) VALUES ('u-st1','u-st1','x'), ('u-st2','u-st2','x')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	return pool
}

// Scenario: User enforcement: A row written without a status reads as active
func TestUserStatusDefaultsToActive(t *testing.T) {
	pool := statusPool(t)
	ctx := context.Background()

	if got := statusColumnCount(t, pool); got != len(statusColumns) {
		t.Fatalf("status columns = %d, want %d", got, len(statusColumns))
	}
	if got := statusIndexCount(t, pool); got < 1 {
		t.Fatalf("status index missing")
	}
	rows, err := pool.Query(ctx, `SELECT id, status, status_reason, status_until FROM users WHERE id LIKE 'u-st%' ORDER BY id`)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var id, status string
		var reason *string
		var until any
		if err := rows.Scan(&id, &status, &reason, &until); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if status != "active" {
			t.Errorf("user %s status = %q, want active", id, status)
		}
		if reason != nil && *reason != "" {
			t.Errorf("user %s status_reason = %q, want empty", id, *reason)
		}
		if until != nil {
			t.Errorf("user %s status_until = %v, want NULL", id, until)
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("users read = %d, want 2", seen)
	}
}

// Scenario: User enforcement: Unknown status value is refused by the schema
func TestUserStatusCheckConstraint(t *testing.T) {
	pool := statusPool(t)
	ctx := context.Background()

	for _, ok := range []string{"active", "restricted", "suspended", "banned"} {
		if _, err := pool.Exec(ctx, `UPDATE users SET status=$1 WHERE id='u-st1'`, ok); err != nil {
			t.Errorf("status %q rejected: %v", ok, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET status='banned' WHERE id='u-st1'`); err != nil {
		t.Fatal(err)
	}

	assertCheck := func(label string, err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("%s: err = %v, want check_violation 23514", label, err)
		}
	}
	_, err := pool.Exec(ctx, `UPDATE users SET status='frozen' WHERE id='u-st1'`)
	assertCheck("update frozen", err)
	_, err = pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, status) VALUES ('u-st3','u-st3','x','frozen')`)
	assertCheck("insert frozen", err)

	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM users WHERE id='u-st1'`).Scan(&status); err != nil || status != "banned" {
		t.Errorf("row after refused update = %q (err %v), want banned unchanged", status, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE id='u-st3'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("refused insert left %d rows (err %v)", n, err)
	}
}
