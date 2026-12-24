package app_test

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestServerExitsNonZeroWithoutDatabaseURL(t *testing.T) {
	bin := t.TempDir() + "/server"
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	_, osURL := startOpenSearch(t)

	for name, tc := range map[string]struct {
		env  []string
		want string
	}{
		"production without a database url":           {[]string{"ENV=production"}, "DATABASE_URL"},
		"production with an empty database url":       {[]string{"ENV=production", "DATABASE_URL="}, "DATABASE_URL"},
		"production with an unreachable database url": {[]string{"ENV=production", "DATABASE_URL=" + closedDatabaseURL}, "postgres"},
		"local with an unreachable database url":      {[]string{"ENV=local", "DATABASE_URL=" + closedDatabaseURL}, "postgres"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*bootBound)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin)
			cmd.Env = append([]string{
				"PATH=" + os.Getenv("PATH"), "GRPC_HOST=127.0.0.1", "GRPC_PORT=" + strconv.Itoa(testkit.FreePort(t)),
				"OPENSEARCH_URL=" + osURL,
			}, tc.env...)
			out, _ := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("the server did not exit:\n%s", out)
			}
			if code := cmd.ProcessState.ExitCode(); code <= 0 {
				t.Fatalf("exit code = %d, want above 0:\n%s", code, out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("output does not name %s:\n%s", tc.want, out)
			}
		})
	}
}
