package app

import (
	"context"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func migrateSettings(url string) config.MigrateSettings {
	s := config.MigrateSettings{}
	s.Env = "local"
	s.Postgres.URL = url
	return s
}

func TestMigrateUpAppliesAllMigrations(t *testing.T) {
	// scenario: An empty database is migrated by the subcommand
	url := freshURL(t)
	if err := Migrate(context.Background(), migrateSettings(url)); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if v, dirty := schemaVersion(t, url); v != latestVersion || dirty {
		t.Fatalf("schema_migrations = %d dirty=%v, want %d clean", v, dirty, latestVersion)
	}

	s := newSettings(t, url, deadBroker)
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := identityv1.NewAuthServiceClient(r.conn)
	if _, err := c.Register(ctx, &identityv1.RegisterRequest{Phone: storetest.Phone("alice"), Password: testPassword, Role: "buyer"}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("Register = %v, want OK", err)
	}
	if res, err := c.Login(ctx, &identityv1.LoginRequest{Identifier: storetest.Phone("alice"), Password: testPassword}); err != nil || res.GetResult().GetToken() == "" {
		t.Fatalf("Login = %v, %v, want a token", res, err)
	}
}

func TestMigrateFailsWhenStateIsDirty(t *testing.T) {
	// scenario: A dirty migration state fails the subcommand
	// scenario: A failed migration leaves no half-started server
	url := freshURL(t)
	execSQL(t, url, `CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`)
	execSQL(t, url, `INSERT INTO schema_migrations VALUES (1, true)`)
	grpcPort, jwksPort := testkit.FreePort(t), testkit.FreePort(t)

	err := Migrate(context.Background(), migrateSettings(url))
	if err == nil {
		t.Fatal("Migrate on a dirty database returned nil")
	}
	if !strings.Contains(err.Error(), "version 1") || !strings.Contains(strings.ToLower(err.Error()), "dirty") {
		t.Errorf("error %q does not name the dirty version 1", err)
	}
	if v, dirty := schemaVersion(t, url); v != 1 || !dirty {
		t.Errorf("schema_migrations = %d dirty=%v, want 1 dirty untouched", v, dirty)
	}
	if tableExists(t, url, "users") {
		t.Error("a migration was applied on a dirty database")
	}
	assertPortFree(t, grpcPort)
	assertPortFree(t, jwksPort)
}

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: The service never migrates at boot
	url := freshURL(t)
	r := start(t, newSettings(t, url, deadBroker))
	waitLive(t, r.conn, r.done)
	r.stop(t)

	for _, table := range []string{"schema_migrations", "users", "sessions", "identity_outbox_events"} {
		if tableExists(t, url, table) {
			t.Errorf("table %s exists after boot; the service must not migrate", table)
		}
	}
}
