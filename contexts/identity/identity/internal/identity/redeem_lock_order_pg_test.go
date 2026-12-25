package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func finishedOrWaiting(t *testing.T, pool *pgxpool.Pool, done <-chan struct{}) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; {
		select {
		case <-done:
			return
		default:
		}
		var waiting int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`).Scan(&waiting); err != nil {
			t.Errorf("read lock waiters: %v", err)
			return
		}
		if waiting > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Error("the concurrent change neither finished nor waited")
			return
		}
	}
}

func redeemDuring(t *testing.T, change func(ctx context.Context, pool *pgxpool.Pool, users *store.PostgresUserRepository) error) (*pgxpool.Pool, string, error) {
	t.Helper()
	ctx := context.Background()
	pool := identityPool(t)
	users, sessions := store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool)
	if _, err := users.Create(ctx, store.User{ID: hoUser, Phone: storetest.Phone("minter"), PasswordHash: "hash", Roles: []string{"seller"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.CreateSession(ctx, store.Session{ID: hoSID, UserID: hoUser}); err != nil {
		t.Fatal(err)
	}
	audit := &fakeAudit{}
	svc := newSvcAudit(t, users, sessions, audit).WithClock(func() time.Time { return hoNow }).
		WithHandoff(store.NewPostgresHandoffRepository(pool))
	minted, err := svc.Mint(userCtx(), hoSID, identityv1.HandoffApp_HANDOFF_APP_SELLER)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	done := make(chan struct{})
	var changeErr error
	audit.onHit = func() {
		go func() {
			defer close(done)
			changeErr = change(ctx, pool, users)
		}()
		finishedOrWaiting(t, pool, done)
	}
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, redeemErr := svc.Redeem(callCtx, minted.Code, identityv1.HandoffApp_HANDOFF_APP_SELLER)
	<-done
	if changeErr != nil {
		t.Fatalf("concurrent change: %v", changeErr)
	}
	return pool, res.Token, redeemErr
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, hoUser).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestErasureDuringARedeemNeitherBlocksItNorLeavesItsSession_Postgres(t *testing.T) {
	pool, token, err := redeemDuring(t, func(ctx context.Context, pool *pgxpool.Pool, _ *store.PostgresUserRepository) error {
		_, err := eraseDueUser(ctx, pool, hoUser, hoNow)
		return err
	})
	if err != nil || token == "" {
		t.Fatalf("redeem during an erasure = %v, want a session", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND status <> 'deleted'`); n != 1 {
		t.Error("the account was erased while the redeem held it")
	}
	if erased, err := eraseDueUser(context.Background(), pool, hoUser, hoNow); err != nil || !erased {
		t.Fatalf("next sweep = %t, %v, want the account erased", erased, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1`); n != 0 {
		t.Errorf("sessions after the erasure = %d, want 0", n)
	}
}

func TestRestrictionDuringARedeemRevokesTheNewSession_Postgres(t *testing.T) {
	pool, token, err := redeemDuring(t, func(ctx context.Context, _ *pgxpool.Pool, users *store.PostgresUserRepository) error {
		_, err := users.SetStatus(ctx, hoUser, store.StatusRestricted, "counterfeit", time.Time{}, hoNow, revokedRow,
			func(store.StatusChange) (store.OutboxRow, error) {
				return store.OutboxRow{EventID: "status", AggregateType: "User", AggregateID: hoUser, EventType: "UserStatusChanged", Payload: []byte("x")}, nil
			})
		return err
	})
	if err != nil || token == "" {
		t.Fatalf("redeem = %v, want a session", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`); n != 0 {
		t.Errorf("live sessions of the restricted user = %d, want 0", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM identity_outbox_events WHERE aggregate_id = $1 AND event_type = 'SessionRevoked'`); n != 2 {
		t.Errorf("SessionRevoked rows = %d, want one for the source and one for the new session", n)
	}
}

func TestRedeemThatWaitsForTheErasureAnswersLikeAnUnknownCode_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := identityPool(t)
	users, sessions := store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool)
	if _, err := users.Create(ctx, store.User{ID: hoUser, Phone: storetest.Phone("minter"), PasswordHash: "hash", Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.CreateSession(ctx, store.Session{ID: hoSID, UserID: hoUser}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, users, sessions).WithClock(func() time.Time { return hoNow }).WithHandoff(store.NewPostgresHandoffRepository(pool))
	minted, err := svc.Mint(userCtx(), hoSID, identityv1.HandoffApp_HANDOFF_APP_SELLER)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET deletion_requested_at = $2, erase_after = $2 WHERE id = $1`, hoUser, hoNow.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var redeemErr error
	erased, err := users.EraseOne(ctx, hoUser, hoNow, revokedRow, func(e store.Erasure) (store.OutboxRow, error) {
		go func() {
			defer close(done)
			_, redeemErr = svc.Redeem(ctx, minted.Code, identityv1.HandoffApp_HANDOFF_APP_SELLER)
		}()
		finishedOrWaiting(t, pool, done)
		return store.OutboxRow{EventID: "erased", AggregateType: "User", AggregateID: e.UserID, EventType: "UserErased", Payload: []byte("x")}, nil
	})
	if err != nil || !erased {
		t.Fatalf("erase = %t, %v", erased, err)
	}
	<-done
	wantUnknownHandoffCode(t, redeemErr)
	if n := countRows(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1`); n != 0 {
		t.Errorf("sessions of the erased user = %d, want 0", n)
	}
}
