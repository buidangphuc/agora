package main_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestServerExitsNonZeroOnRefusedConfig(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "server")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = []string{
		"ENV=production", "GRPC_REFLECTION_ENABLED=true",
		"GRPC_HOST=127.0.0.1", "GRPC_PORT=" + strconv.Itoa(testkit.FreePort(t)),
		"JWKS_URL=http://127.0.0.1:1/jwks", "KAFKA_BROKERS=127.0.0.1:1",
		"UPSTREAM_EVAL_ADDR=127.0.0.1:1", "LOG_KEY_FP_SECRET=s3cret",
	}
	out, _ := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the server did not exit:\n%s", out)
	}
	if code := cmd.ProcessState.ExitCode(); code <= 0 {
		t.Fatalf("exit code = %d, want above 0:\n%s", code, out)
	}
	if !strings.Contains(string(out), "GRPC_REFLECTION_ENABLED") {
		t.Errorf("output does not name GRPC_REFLECTION_ENABLED:\n%s", out)
	}
	if strings.Contains(string(out), "required") {
		t.Errorf("the server refused another setting:\n%s", out)
	}
}
