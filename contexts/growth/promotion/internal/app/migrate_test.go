package app_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/app"
)

func TestExecuteRejectsUnknownSubcommand(t *testing.T) {
	// scenario: An unknown subcommand is refused
	url := testkit.EmptyDB(t).Owner
	port := testkit.FreePort(t)
	migrateEnv(t, url)
	t.Setenv("GRPC_PORT", strconv.Itoa(port))
	t.Setenv("UPSTREAM_LISTING_ADDR", deadBroker)
	t.Setenv("UPSTREAM_AUDIT_ADDR", deadBroker)
	t.Setenv("UPSTREAM_PAYMENT_ADDR", deadBroker)
	for _, args := range [][]string{{"migrate", "up"}, {"serve"}} {
		err := app.Execute(t.Context(), args)
		if err == nil {
			t.Fatalf("Execute(%v) returned nil, want an error", args)
		}
		if !strings.Contains(err.Error(), strings.Join(args, " ")) {
			t.Errorf("Execute(%v) error %q does not name the subcommand", args, err)
		}
		assertPortFree(t, port)
		assertNotMigrated(t, url)
	}
}
