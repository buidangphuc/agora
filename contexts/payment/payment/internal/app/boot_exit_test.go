package app_test

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func exitOf(t *testing.T, bin string, env []string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
	out, _ := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the server did not exit:\n%s", out)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

func bootEnv(t *testing.T, env string, change map[string]string) []string {
	t.Helper()
	vars := map[string]string{
		"ENV": env, "DATABASE_URL": closedDatabaseURL, "KAFKA_BROKERS": deadBroker, "LOG_KEY_FP_SECRET": "s3cret",
		"GRPC_HOST": "127.0.0.1", "GRPC_PORT": strconv.Itoa(testkit.FreePort(t)),
		"UPSTREAM_ORDER_ADDR": "127.0.0.1:1", "UPSTREAM_AUDIT_ADDR": "127.0.0.1:1", "UPSTREAM_VERIFICATION_ADDR": "127.0.0.1:1",
	}
	for k, v := range change {
		vars[k] = v
	}
	out := make([]string, 0, len(vars))
	for k, v := range vars {
		if v != "unset" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func TestServerBinaryExitsNonZeroNamingTheBadSetting(t *testing.T) {
	bin := buildServer(t)
	for name, tc := range map[string]struct{ env, key, value string }{
		"mock payments in production":     {"production", "MOCK_DATA", "payment-provider"},
		"verification address unset":      {"local", "UPSTREAM_VERIFICATION_ADDR", "unset"},
		"verification address blank":      {"local", "UPSTREAM_VERIFICATION_ADDR", "  "},
		"negative payout hold days":       {"local", "PAYOUT_HOLD_DAYS", "-1"},
		"payout hold days not a number":   {"local", "PAYOUT_HOLD_DAYS", "abc"},
		"payout hold window not a period": {"local", "PAYOUT_HOLD_WINDOW", "soon"},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := exitOf(t, bin, bootEnv(t, tc.env, map[string]string{tc.key: tc.value}))
			if code <= 0 {
				t.Errorf("exit code = %d, want above 0", code)
			}
			if !strings.Contains(out, tc.key) || strings.Contains(out, "postgres") {
				t.Errorf("output must name %s and stop before the database:\n%s", tc.key, out)
			}
		})
	}
	if _, out := exitOf(t, bin, bootEnv(t, "production", nil)); !strings.Contains(out, "postgres") {
		t.Errorf("without a bad setting the boot must reach the database:\n%s", out)
	}
}
