package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

var pwNow = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func pwEnv(t testing.TB, user string) (*pgxpool.Pool, *store.PostgresUserRepository) {
	t.Helper()
	pool := latestPool(t)
	seedUser(t, pool, user, "'{buyer}'")
	return pool, store.NewPostgresUserRepository(pool)
}

func seedToken(t testing.TB, pool *pgxpool.Pool, hash, user string, expires time.Time) {
	t.Helper()
	execAll(t, pool, `INSERT INTO password_reset_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, hash, user, expires)
}

func pwHashOf(t testing.TB, pool *pgxpool.Pool, user string) string {
	t.Helper()
	var h string
	if err := pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id = $1`, user).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestResetPasswordTxConcurrentSameTokenOneWinner(t *testing.T) {
	pool, repo := pwEnv(t, "u-race")
	seedToken(t, pool, "tok-race", "u-race", pwNow.Add(time.Hour))
	const n = 8
	var wins, used atomic.Int32
	hashes := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		hashes[i] = "hash-" + string(rune('a'+i))
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			err := repo.ResetPassword(context.Background(), "tok-race", h, pwNow, revokeEnqueue)
			switch {
			case err == nil:
				wins.Add(1)
			case errors.Is(err, store.ErrTokenAlreadyUsed):
				used.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(hashes[i])
	}
	wg.Wait()
	if wins.Load() != 1 || used.Load() != n-1 {
		t.Fatalf("wins %d, already used %d", wins.Load(), used.Load())
	}
	got := pwHashOf(t, pool, "u-race")
	found := false
	for _, h := range hashes {
		if h == got {
			found = true
		}
	}
	if !found {
		t.Fatalf("stored hash %q is none of the submitted ones", got)
	}
}

func TestResetPasswordTxRollsBackClaimOnFailure(t *testing.T) {
	pool, repo := pwEnv(t, "u-rbk")
	seedSessions(t, pool, "u-rbk", "s-1")
	seedToken(t, pool, "tok-rbk", "u-rbk", pwNow.Add(time.Hour))
	failing := func(store.Session) (store.OutboxRow, error) { return store.OutboxRow{}, errors.New("boom") }
	if err := repo.ResetPassword(context.Background(), "tok-rbk", "newhash", pwNow, failing); err == nil {
		t.Fatal("expected failure")
	}
	if n := intOf(t, pool, `SELECT count(*) FROM password_reset_tokens WHERE token_hash = 'tok-rbk' AND NOT used`); n != 1 {
		t.Fatal("the claim was not rolled back")
	}
	if pwHashOf(t, pool, "u-rbk") != "hash" {
		t.Fatal("password changed despite the rollback")
	}
	if err := repo.ResetPassword(context.Background(), "tok-rbk", "newhash", pwNow, revokeEnqueue); err != nil {
		t.Fatalf("token no longer usable: %v", err)
	}
}

func TestResetPasswordTxInvalidatesOtherTokens(t *testing.T) {
	pool, repo := pwEnv(t, "u-tok")
	for _, h := range []string{"t1", "t2", "t3"} {
		seedToken(t, pool, h, "u-tok", pwNow.Add(time.Hour))
	}
	if err := repo.ResetPassword(context.Background(), "t1", "newhash", pwNow, revokeEnqueue); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"t2", "t3"} {
		if err := repo.ResetPassword(context.Background(), h, "other", pwNow, revokeEnqueue); !errors.Is(err, store.ErrTokenAlreadyUsed) {
			t.Fatalf("token %s = %v, want already used", h, err)
		}
	}
	if pwHashOf(t, pool, "u-tok") != "newhash" {
		t.Fatal("password overwritten by a dead token")
	}
}

func TestResetPasswordTxExpiredAndUnknown(t *testing.T) {
	pool, repo := pwEnv(t, "u-exp")
	seedToken(t, pool, "tok-exp", "u-exp", pwNow)
	if err := repo.ResetPassword(context.Background(), "tok-exp", "h", pwNow.Add(time.Second), revokeEnqueue); !errors.Is(err, store.ErrTokenExpired) {
		t.Fatalf("err = %v, want expired", err)
	}
	if err := repo.ResetPassword(context.Background(), "nope", "h", pwNow, revokeEnqueue); !errors.Is(err, store.ErrTokenNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	if err := repo.ResetPassword(context.Background(), "tok-exp", "h", pwNow, revokeEnqueue); err != nil {
		t.Fatalf("expiry boundary must be inclusive: %v", err)
	}
}

func TestResetPasswordTxRevokesAllSessionsWithEvents(t *testing.T) {
	pool, repo := pwEnv(t, "u-all")
	seedSessions(t, pool, "u-all", "s-1", "s-2")
	seedToken(t, pool, "tok-all", "u-all", pwNow.Add(time.Hour))
	if err := repo.ResetPassword(context.Background(), "tok-all", "newhash", pwNow, revokeEnqueue); err != nil {
		t.Fatal(err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE user_id = 'u-all' AND revoked`); n != 2 {
		t.Fatalf("revoked = %d, want 2", n)
	}
	if n := revokedRows(t, pool, "u-all"); n != 2 {
		t.Fatalf("SessionRevoked rows = %d, want 2", n)
	}
}

func TestUpdatePasswordTxRollsBackWhenEnqueueFails(t *testing.T) {
	pool, repo := pwEnv(t, "u-upd")
	seedSessions(t, pool, "u-upd", "s-1", "s-2")
	failing := func(store.Session) (store.OutboxRow, error) { return store.OutboxRow{}, errors.New("boom") }
	if err := repo.UpdatePassword(context.Background(), "u-upd", "hash", "newhash", "", failing); err == nil {
		t.Fatal("expected failure")
	}
	if pwHashOf(t, pool, "u-upd") != "hash" {
		t.Fatal("hash changed")
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE user_id = 'u-upd' AND revoked`); n != 0 {
		t.Fatalf("revoked = %d, want 0", n)
	}
}

func TestUpdatePasswordTxSkipsAlreadyRevoked(t *testing.T) {
	pool, repo := pwEnv(t, "u-skip")
	seedSessions(t, pool, "u-skip", "s-live", "s-dead")
	execAll(t, pool, `UPDATE sessions SET revoked = true WHERE id = 's-dead'`)
	if err := repo.UpdatePassword(context.Background(), "u-skip", "hash", "newhash", "", revokeEnqueue); err != nil {
		t.Fatal(err)
	}
	if n := revokedRows(t, pool, "u-skip"); n != 1 {
		t.Fatalf("SessionRevoked rows = %d, want 1", n)
	}
}

func TestUpdatePasswordTxKeepsCallerSession(t *testing.T) {
	pool, repo := pwEnv(t, "u-keep")
	seedSessions(t, pool, "u-keep", "s-cur", "s-b")
	if err := repo.UpdatePassword(context.Background(), "u-keep", "hash", "newhash", "s-cur", revokeEnqueue); err != nil {
		t.Fatal(err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE id = 's-cur' AND NOT revoked`); n != 1 {
		t.Fatal("caller session revoked")
	}
	if n := revokedRows(t, pool, "u-keep"); n != 1 {
		t.Fatalf("SessionRevoked rows = %d, want 1", n)
	}
	if err := repo.UpdatePassword(context.Background(), "u-ghost", "hash", "h", "", revokeEnqueue); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown user = %v, want ErrNotFound", err)
	}
}

func TestUpdatePasswordTxSerialisesAgainstCreateSession(t *testing.T) {
	pool, repo := pwEnv(t, "u-ser")
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = 'u-ser' FOR SHARE`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions (id, user_id) VALUES ('s-inflight', 'u-ser')`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- repo.UpdatePassword(ctx, "u-ser", "hash", "newhash", "", revokeEnqueue) }()
	select {
	case err := <-done:
		t.Fatalf("UpdatePassword finished while a login held the user row: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE id = 's-inflight' AND revoked`); n != 1 {
		t.Fatal("the in-flight login's session survived the password change")
	}
}
