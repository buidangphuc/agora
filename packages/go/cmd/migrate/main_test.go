package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func folder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "runner")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, sql := range map[string]string{
		"0001_init.up.sql":   "CREATE TABLE first (id int);",
		"0002_second.up.sql": "CREATE TABLE second (id int);",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func emptyDatabase(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "runner")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0001_nothing.up.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	url := testkit.MigratedFrom(t, dir).Owner
	exec(t, url, "DELETE FROM schema_migrations")
	return url
}

func exec(t *testing.T, url, sql string) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func version(t *testing.T, url string) (v int, dirty bool) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err := conn.QueryRow(context.Background(), "SELECT version, dirty FROM schema_migrations").Scan(&v, &dirty); err != nil {
		t.Fatalf("version: %v", err)
	}
	return v, dirty
}

func TestRunAppliesTheFolderOnce(t *testing.T) {
	url, dir := emptyDatabase(t), folder(t)
	for range 2 {
		if err := run(context.Background(), []string{dir}, url); err != nil {
			t.Fatal(err)
		}
		if v, dirty := version(t, url); v != 2 || dirty {
			t.Fatalf("version = %d, dirty = %v, want 2 and clean", v, dirty)
		}
	}
}

func TestRunRefusesADirtyDatabase(t *testing.T) {
	url := emptyDatabase(t)
	exec(t, url, "INSERT INTO schema_migrations VALUES (1, true)")
	if err := run(context.Background(), []string{folder(t)}, url); err == nil || !strings.Contains(err.Error(), "Dirty database version 1") {
		t.Fatalf("err = %v, want the dirty version", err)
	}
	if v, dirty := version(t, url); v != 1 || !dirty {
		t.Fatalf("version = %d, dirty = %v, want 1 and dirty", v, dirty)
	}
}

func TestAStoppedRunIsNotASuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx, []string{folder(t)}, emptyDatabase(t)); err == nil {
		t.Fatal("a stopped run returned no error")
	}
}

func TestRunNamesWhatIsMissing(t *testing.T) {
	const closed = "postgres://u:hidden@127.0.0.1:1/db?sslmode=disable"
	dir := folder(t)
	for _, c := range []struct {
		name string
		args []string
		url  string
		want string
	}{
		{"no argument", nil, closed, "usage: migrate"},
		{"two arguments", []string{dir, "up"}, closed, "usage: migrate"},
		{"no folder", []string{filepath.Join(dir, "ghost")}, closed, "ghost is not a folder with migrations"},
		{"a file", []string{filepath.Join(dir, "0001_init.up.sql")}, closed, "is not a folder with migrations"},
		{"a folder without SQL", []string{t.TempDir()}, closed, "is not a folder with migrations"},
		{"no address", []string{dir}, "", "DATABASE_URL"},
		{"a malformed address", []string{dir}, "postgres://u:hidden@host:port/db", "DATABASE_URL"},
		{"an unreachable database", []string{dir}, closed, "connection refused"},
		{"the host of an unreachable database", []string{dir}, closed, "127.0.0.1:1"},
		{"an unreachable database of the other scheme", []string{dir}, strings.Replace(closed, "postgres:", "postgresql:", 1), "127.0.0.1:1"},
		{"a password with a character that is not escaped", []string{dir}, "postgres://u:1/hidden@127.0.0.1:1/db", "database URL"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := run(ctx, c.args, c.url)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if strings.Contains(err.Error(), "hidden") {
				t.Fatalf("the error shows the password: %v", err)
			}
		})
	}
}
