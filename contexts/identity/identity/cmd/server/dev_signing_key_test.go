package main_test

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestServerExitsNonZeroOnDevSigningKey(t *testing.T) {
	raw, err := os.ReadFile("../../../../../infra/compose/services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`JWT_PRIVATE_KEY: '+(-----BEGIN [^']+)'`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("no JWT_PRIVATE_KEY in infra/compose/services.yaml")
	}
	devKey := string(m[1])
	bin := buildServer(t)

	for name, tc := range map[string]struct{ kid, want string }{
		"development kid":                   {"dev-2026", "JWT_KID"},
		"development key under another kid": {"renamed-kid", "JWT_PRIVATE_KEY"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin)
			cmd.Env = []string{
				"ENV=production", "GRPC_HOST=127.0.0.1", "GRPC_PORT=" + strconv.Itoa(testkit.FreePort(t)),
				"DATABASE_URL=" + closedDatabaseURL, "KAFKA_BROKERS=127.0.0.1:1", "LOG_KEY_FP_SECRET=s3cret",
				"UPSTREAM_AUDIT_ADDR=127.0.0.1:1", "UPSTREAM_ORDER_ADDR=127.0.0.1:1", "UPSTREAM_PAYMENT_ADDR=127.0.0.1:1",
				"JWT_PRIVATE_KEY=" + devKey, "JWT_KID=" + tc.kid, "REFRESH_TOKEN_HMAC_SECRET=" + strings.Repeat("r", 32),
				"SELLER_TERMS_VERSIONS=V1", "LEGAL_TERMS_VERSIONS=2026-11", "PRIVACY_POLICY_VERSIONS=2026-11",
			}
			out, _ := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal("the server did not exit")
			}
			if code := cmd.ProcessState.ExitCode(); code <= 0 {
				t.Fatalf("exit code = %d, want above 0", code)
			}
			if !strings.Contains(string(out), "refusing to start: "+tc.want) {
				t.Errorf("output does not refuse %s", tc.want)
			}
			if strings.Contains(string(out), devKey[30:70]) {
				t.Error("output carries key material")
			}
		})
	}
}
