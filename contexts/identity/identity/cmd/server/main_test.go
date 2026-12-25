package main_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"

func buildServer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "server")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	return bin
}

func runServer(t *testing.T, bin, url string, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"),
		"ENV=local", "DATABASE_URL=" + url,
		"GRPC_PORT=" + strconv.Itoa(testkit.FreePort(t)),
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("server %v did not exit: it started a listener or hangs\n%s", args, out)
	}
	if err == nil {
		return string(out), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	}
	t.Fatalf("run server %v: %v", args, err)
	return "", -1
}

func count(t *testing.T, url, from string) int {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(context.Background())
	var n int
	if err := conn.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestServerRefusesArguments(t *testing.T) {
	bin := buildServer(t)
	for _, args := range [][]string{{"migrate"}, {"migrate", "down"}, {"migrate", "up"}, {"serve"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			url := testkit.EmptyDB(t).Owner
			out, code := runServer(t, bin, url, args...)
			if code == 0 {
				t.Fatalf("%v exit = 0, want non-zero\n%s", args, out)
			}
			if !strings.Contains(strings.ToLower(out), "usage") {
				t.Errorf("%v printed no usage line:\n%s", args, out)
			}
			if n := count(t, url, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'") + count(t, url, "schema_migrations"); n != 0 {
				t.Errorf("%v changed the database", args)
			}
		})
	}
}
