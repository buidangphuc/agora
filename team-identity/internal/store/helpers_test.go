package store_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/migrate"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-identity/internal/store"
)

func schemaDSN(t testing.TB) string {
	t.Helper()
	return testkit.Schema(t, testkit.SharedPostgres(t))
}

func openPool(t testing.TB, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func latestPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := schemaDSN(t)
	if err := migrate.Up(context.Background(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return openPool(t, dsn)
}

func migrationSQL(t testing.TB, name string) string {
	t.Helper()
	b, err := fs.ReadFile(store.Migrations(), name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

const (
	outboxTable      = "identity_outbox_events"
	evSessionRevoked = "platform.identity.v1.SessionRevoked"
)

func relayRecords(t testing.TB, pool *pgxpool.Pool, want int) []testkit.Record {
	t.Helper()
	ob, err := store.Outbox(pool)
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	rec := testkit.NewRecorder()
	relayer, err := outbox.NewRelayer(ob, rec, outbox.RelayerOptions{
		Topic:  "identity.events",
		Config: config.Outbox{BatchSize: 10, ClaimLock: time.Minute},
	})
	if err != nil {
		t.Fatalf("relayer: %v", err)
	}
	for i := 0; i < 10 && len(rec.Records()) < want; i++ {
		if _, err := relayer.RelayOnce(context.Background()); err != nil {
			t.Fatalf("relay once: %v", err)
		}
	}
	return rec.Records()
}

func relayValues(t testing.TB, pool *pgxpool.Pool, want int) []string {
	t.Helper()
	var out []string
	for _, r := range relayRecords(t, pool, want) {
		out = append(out, string(r.Value))
	}
	return out
}
