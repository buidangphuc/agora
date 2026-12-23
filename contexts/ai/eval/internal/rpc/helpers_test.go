package rpc_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

type seed struct {
	id        string
	feature   string
	scenario  string
	synthetic bool
	user      string
}

func (s seed) hmac() string {
	if s.user != "" {
		return s.user
	}
	if s.synthetic {
		return ""
	}
	return "hmac-" + s.id
}

type fakeLangfuse struct {
	mu     sync.Mutex
	traces []langfuse.Trace
	fail   error
	onGet  func(id string)
}

func (f *fakeLangfuse) ListTraces(_ context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return langfuse.TracePage{}, f.fail
	}
	var all []langfuse.Trace
	for _, tr := range f.traces {
		for _, tag := range tr.Tags {
			if tag == q.Tag {
				all = append(all, tr)
				break
			}
		}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pages := (len(all) + limit - 1) / limit
	lo := min((page-1)*limit, len(all))
	hi := min(lo+limit, len(all))
	return langfuse.TracePage{Traces: all[lo:hi], TotalPages: pages}, nil
}

func (f *fakeLangfuse) GetTrace(_ context.Context, id string) (langfuse.Trace, error) {
	f.mu.Lock()
	hook := f.onGet
	f.mu.Unlock()
	if hook != nil {
		hook(id)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return langfuse.Trace{}, f.fail
	}
	for _, tr := range f.traces {
		if tr.ID == id {
			return tr, nil
		}
	}
	return langfuse.Trace{}, fmt.Errorf("trace %s not found", id)
}

func (f *fakeLangfuse) ListScores(context.Context, langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	return langfuse.ScorePage{}, nil
}
func (f *fakeLangfuse) CreateScore(context.Context, langfuse.Score) error { return nil }
func (f *fakeLangfuse) DeleteScore(context.Context, string) error         { return nil }

func (f *fakeLangfuse) setFail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

func (f *fakeLangfuse) setOnGet(fn func(id string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onGet = fn
}

func (f *fakeLangfuse) add(tr ...langfuse.Trace) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.traces = append(f.traces, tr...)
}

func traceFor(s seed) langfuse.Trace {
	tags := []string{"assistant", "feature:" + s.feature, "arm:control"}
	if s.synthetic {
		tags = append(tags, "synthetic")
		if s.scenario != "" {
			tags = append(tags, "scenario:"+s.scenario)
		}
	}
	return langfuse.Trace{
		ID: s.id, Timestamp: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), UserID: s.hmac(),
		Tags: tags, RequestID: "req-" + s.id, GuardVerdict: "pass",
		Question: "question " + s.id, Answer: "answer " + s.id, Cards: []byte(`[{"title":"A","price":100,"currency":"VND","image_url":"u"}]`),
		Context: "context " + s.id,
	}
}

func synth(feature, scenario string, n int) []seed {
	out := make([]seed, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, seed{id: fmt.Sprintf("s-%s-%s-%d", feature, scenario, i), feature: feature, scenario: scenario, synthetic: true})
	}
	return out
}

func realSeeds(feature string, n int) []seed {
	out := make([]seed, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, seed{id: fmt.Sprintf("r-%s-%d", feature, i), feature: feature})
	}
	return out
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalrpc_" + hex.EncodeToString(raw[:])
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	s := config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: testkit.FreePort(t), ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: u.String()},
	}
	if err := app.Migrate(ctx, s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func snapshot(t *testing.T, pool *pgxpool.Pool, seeds ...seed) {
	t.Helper()
	ids := make([]string, 0, len(seeds))
	reqs := make([]string, 0, len(seeds))
	feats := make([]string, 0, len(seeds))
	tags := make([]string, 0, len(seeds))
	users := make([]string, 0, len(seeds))
	for _, s := range seeds {
		users = append(users, s.hmac())
		tr := traceFor(s)
		ids = append(ids, s.id)
		reqs = append(reqs, tr.RequestID)
		feats = append(feats, s.feature)
		tg := ""
		for i, x := range tr.Tags {
			if i > 0 {
				tg += ","
			}
			tg += x
		}
		tags = append(tags, tg)
	}
	_, err := pool.Exec(context.Background(), `
INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts)
SELECT i, r, h, string_to_array(g, ','), f, now()
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[]) AS u(i, r, f, g, h)`, ids, reqs, feats, tags, users)
	if err != nil {
		t.Fatalf("seed snapshots: %v", err)
	}
}

func env(t *testing.T, seeds ...seed) (*rpc.AdminService, *pgxpool.Pool, *fakeLangfuse) {
	t.Helper()
	pool := newDB(t)
	lf := &fakeLangfuse{}
	for _, s := range seeds {
		lf.add(traceFor(s))
	}
	snapshot(t, pool, seeds...)
	return rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: lf}), pool, lf
}

type recLocker struct {
	mu    sync.Mutex
	calls []string
}

func (l *recLocker) LockUserForIngest(ctx context.Context, tx pgx.Tx, userHMAC string) (bool, error) {
	l.mu.Lock()
	l.calls = append(l.calls, userHMAC)
	l.mu.Unlock()
	return store.LockUserForIngest(ctx, tx, userHMAC)
}

func (l *recLocker) locked() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.calls)
}

func envLocked(t *testing.T, seeds ...seed) (*rpc.AdminService, *pgxpool.Pool, *fakeLangfuse, *recLocker) {
	t.Helper()
	pool := newDB(t)
	lf := &fakeLangfuse{}
	for _, s := range seeds {
		lf.add(traceFor(s))
	}
	snapshot(t, pool, seeds...)
	l := &recLocker{}
	return rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: lf, IngestLocker: l}), pool, lf, l
}

func tombstone(t *testing.T, pool *pgxpool.Pool, userHMAC string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO eval_erased_users (user_hmac) VALUES ($1) ON CONFLICT DO NOTHING`, userHMAC); err != nil {
		t.Fatal(err)
	}
}

func asAdmin() context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{
		ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"eval.admin", "eval.label"},
	})
}

func asLabeler() context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{
		ID: "labeler-1", Type: auth.TypeUser, Scopes: []string{"eval.label"},
	})
}

func asBuyer() context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{
		ID: "buyer-1", Type: auth.TypeUser, Scopes: []string{"ai:use"},
	})
}

func code(err error) codes.Code { return status.Code(err) }

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}
