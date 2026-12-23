package consent_test

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/consent"
)

type fakeConsent struct {
	mu      sync.Mutex
	granted map[string]bool
	err     error
	calls   []string
}

func (f *fakeConsent) GetUserConsent(_ context.Context, userID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, userID)
	if f.err != nil {
		return false, f.err
	}
	return f.granted[userID], nil
}

func (f *fakeConsent) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeConsent) asked(user string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == user {
			return true
		}
	}
	return false
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalconsent_" + hex.EncodeToString(raw[:])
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
	allowBehaviourSource(t, pool)
	return pool
}

func allowBehaviourSource(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `ALTER TABLE eval_labels DROP CONSTRAINT IF EXISTS eval_labels_source_check`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch', 'moderator_review', 'buyer_thumb', 'behaviour'))`); err != nil {
		t.Fatal(err)
	}
}

func addLabel(t *testing.T, pool *pgxpool.Pool, labeler, trace, source, criterion string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source) VALUES ($1, $2, $3, 'pass', 'covert', $4)`,
		labeler, trace, criterion, source); err != nil {
		t.Fatalf("seed label: %v", err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

const hmacKey = "consent-sweep-test-key"

func userHMAC(user string) string {
	m := hmac.New(sha256.New, []byte(hmacKey))
	m.Write([]byte(user))
	return hex.EncodeToString(m.Sum(nil))
}

func sweeper(pool *pgxpool.Pool, c *fakeConsent) *consent.Sweeper {
	return consent.New(consent.Config{Pool: pool, Consent: c, UserHMACKey: hmacKey})
}

func TestWithdrawnConsentDeletesCovertLabels_ER27(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{"buyer-keep": true}}
	addLabel(t, pool, "buyer-gone", "t-1", "buyer_thumb", "helpful")
	addLabel(t, pool, "buyer-gone", "t-2", "behaviour", "click")
	addLabel(t, pool, "buyer-gone", "t-3", "behaviour", "repeat")
	addLabel(t, pool, "buyer-keep", "t-4", "buyer_thumb", "helpful")
	addLabel(t, pool, "buyer-keep", "t-5", "behaviour", "click")
	if err := sweeper(pool, c).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE labeler_id = 'buyer-gone'`); n != 0 {
		t.Errorf("withdrawn buyer labels = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE labeler_id = 'buyer-keep'`); n != 2 {
		t.Errorf("consenting buyer labels = %d, want 2", n)
	}
}

func TestWithdrawnConsentDeletesOnlyThatUsersCovertRowsKeepsBatch_ER27(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{}}
	addLabel(t, pool, "buyer-gone", "t-1", "buyer_thumb", "helpful")
	addLabel(t, pool, "buyer-gone", "t-2", "batch", "helpful")
	if err := sweeper(pool, c).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb'`); n != 0 {
		t.Errorf("thumbs = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'batch'`); n != 1 {
		t.Errorf("batch labels = %d, want 1", n)
	}
}

func TestModeratorLabelsKept(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{}}
	addLabel(t, pool, "buyer-gone", "t-1", "buyer_thumb", "helpful")
	addLabel(t, pool, "mod-1", "t-1", "moderator_review", "moderation")
	if err := sweeper(pool, c).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'moderator_review' AND trace_id = 't-1'`); n != 1 {
		t.Errorf("moderator labels = %d, want 1 (ER-28)", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb'`); n != 0 {
		t.Errorf("thumbs = %d, want 0", n)
	}
	if c.asked("mod-1") {
		t.Error("consent looked up for moderator, want none (ER-28)")
	}
}

func TestSweepIdentityOutage(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{}}
	c.setErr(errors.New("identity unavailable"))
	addLabel(t, pool, "buyer-gone", "t-1", "buyer_thumb", "helpful")
	addLabel(t, pool, "buyer-gone", "t-2", "behaviour", "click")
	s := sweeper(pool, c)
	if err := s.SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce must not return error on identity outage: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 2 {
		t.Errorf("labels = %d, want 2 (nothing deleted, ER-29)", n)
	}
	if got := s.Stats().Errors; got != 1 {
		t.Errorf("errors = %d, want 1 (ER-29)", got)
	}
	c.setErr(nil)
	if err := s.SweepOnce(context.Background()); err != nil {
		t.Fatalf("next cycle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 0 {
		t.Errorf("labels after recovery = %d, want 0 (ER-29 next cycle runs)", n)
	}
	if got := s.Stats().Errors; got != 1 {
		t.Errorf("errors after recovery = %d, want still 1", got)
	}
}

func TestWithdrawnConsentDeletesFeedbackAndBehaviour_ER27(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{"buyer-keep": true}}
	addLabel(t, pool, "buyer-gone", "t-1", "buyer_thumb", "helpful")
	addLabel(t, pool, "buyer-keep", "t-2", "buyer_thumb", "helpful")
	for _, u := range []string{"buyer-gone", "buyer-keep"} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO eval_buyer_feedback (request_id, user_hmac, helpful) VALUES ($1, $2, true)`, "req-"+u, userHMAC(u)); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), `INSERT INTO eval_behaviour (request_id, user_hmac, label) VALUES ($1, $2, 'click')`, "req-"+u, userHMAC(u)); err != nil {
			t.Fatal(err)
		}
	}
	if err := sweeper(pool, c).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	gone, keep := userHMAC("buyer-gone"), userHMAC("buyer-keep")
	if n := count(t, pool, `SELECT count(*) FROM eval_buyer_feedback WHERE user_hmac = $1`, gone); n != 0 {
		t.Errorf("withdrawn buyer feedback rows = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_behaviour WHERE user_hmac = $1`, gone); n != 0 {
		t.Errorf("withdrawn buyer behaviour rows = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_buyer_feedback WHERE user_hmac = $1`, keep); n != 1 {
		t.Errorf("consenting buyer feedback rows = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_behaviour WHERE user_hmac = $1`, keep); n != 1 {
		t.Errorf("consenting buyer behaviour rows = %d, want 1", n)
	}
}

func TestWithdrawnConsentDeletesPendingVotes(t *testing.T) {
	pool := newDB(t)
	c := &fakeConsent{granted: map[string]bool{"buyer-keep": true}}
	for _, u := range []string{"buyer-gone", "buyer-keep"} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO eval_pending_feedback (request_id, principal_id, principal_hmac, verdict, expires_at)
VALUES ($1, $2, $3, 'pass', now() + interval '1 hour')`, "req-"+u, u, userHMAC(u)); err != nil {
			t.Fatal(err)
		}
	}
	if err := sweeper(pool, c).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_pending_feedback WHERE principal_id = 'buyer-gone'`); n != 0 {
		t.Errorf("withdrawn buyer pending votes = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_pending_feedback WHERE principal_id = 'buyer-keep'`); n != 1 {
		t.Errorf("consenting buyer pending votes = %d, want 1", n)
	}
}
