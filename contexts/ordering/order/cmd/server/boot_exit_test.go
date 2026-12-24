package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestServerExitsNonZeroWithoutDatabaseURL(t *testing.T) {
	bin := buildServer(t)
	production := []string{
		"ENV=production", "KAFKA_BROKERS=127.0.0.1:1", "LOG_KEY_FP_SECRET=s3cret",
		"GRPC_HOST=127.0.0.1", "GRPC_PORT=" + strconv.Itoa(testkit.FreePort(t)),
		"UPSTREAM_LISTING_ADDR=127.0.0.1:1", "UPSTREAM_IDENTITY_ADDR=127.0.0.1:1",
		"UPSTREAM_PROMOTION_ADDR=127.0.0.1:1", "UPSTREAM_AUDIT_ADDR=127.0.0.1:1",
	}
	for name, env := range map[string][]string{
		"unset": production,
		"empty": append(production[:len(production):len(production)], "DATABASE_URL="),
	} {
		t.Run(name, func(t *testing.T) {
			r := runServer(t, bin, env)
			if r.code <= 0 {
				t.Errorf("exit code = %d, want above 0", r.code)
			}
			if !strings.Contains(r.stderr, "DATABASE_URL") {
				t.Errorf("stderr does not name DATABASE_URL: %q", r.stderr)
			}
		})
	}

	r := runServer(t, bin, append(production, "DATABASE_URL="+closedDatabaseURL))
	if strings.Contains(r.stderr, "DATABASE_URL") || !strings.Contains(r.stderr, "postgres") {
		t.Errorf("with DATABASE_URL set the boot must reach the database: %q", r.stderr)
	}
}
