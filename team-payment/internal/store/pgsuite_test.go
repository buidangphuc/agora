package store_test

import (
	"context"
	"io/fs"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/migrate"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-payment/internal/store"
)

const outboxTable = "payment_outbox_events"

func migrationSQL(t *testing.T, name string) string {
	t.Helper()
	body, err := fs.ReadFile(store.Migrations(), name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(body)
}

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func newOutbox(t *testing.T, pool *pgxpool.Pool) *outbox.Store {
	t.Helper()
	s, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	return s
}

func newRelayer(t *testing.T, s *outbox.Store, pub outbox.Publisher) *outbox.Relayer {
	t.Helper()
	r, err := outbox.NewRelayer(s, pub, outbox.RelayerOptions{
		Topic:       "payment.events",
		Config:      config.Outbox{BatchSize: 100},
		BaseBackoff: 1,
		MaxBackoff:  2,
	})
	if err != nil {
		t.Fatalf("relayer: %v", err)
	}
	return r
}

func relayUntilQuiet(t *testing.T, r *outbox.Relayer, passes int) {
	t.Helper()
	for i := 0; i < passes; i++ {
		rep, err := r.RelayOnce(context.Background())
		if err != nil {
			t.Fatalf("relay pass %d: %v", i, err)
		}
		if rep.Claimed == 0 {
			return
		}
	}
}

func makeDue(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	mustExec(t, pool, `UPDATE `+outboxTable+` SET available_at = now() - interval '1 second', locked_until = NULL WHERE status = 'pending'`)
}

type scriptedPublisher struct {
	mu      sync.Mutex
	calls   map[string]int
	order   []string
	failFn  func(value string, call int) error
	publish []string
}

func newScriptedPublisher(failFn func(value string, call int) error) *scriptedPublisher {
	return &scriptedPublisher{calls: map[string]int{}, failFn: failFn}
}

func (p *scriptedPublisher) PublishRecord(_ context.Context, rec *kgo.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	v := string(rec.Value)
	p.calls[v]++
	if p.failFn != nil {
		if err := p.failFn(v, p.calls[v]); err != nil {
			return err
		}
	}
	p.publish = append(p.publish, v)
	return nil
}

func (p *scriptedPublisher) published() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.publish...)
}

func (p *scriptedPublisher) callCount(v string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[v]
}
