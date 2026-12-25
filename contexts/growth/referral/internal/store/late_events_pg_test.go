package store_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	tombstoneSecret = "store-test-secret"
	tombstoneRows   = `SELECT row_to_json(e)::text FROM referral_erased_users e`
)

func erasureRepo(t *testing.T) (*pgxpool.Pool, *store.PostgresReferralRepo) {
	t.Helper()
	pool := schemaPool(t)
	return pool, store.NewPostgresReferralRepo(pool, store.WithTombstoneSecret(tombstoneSecret))
}

func TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry(t *testing.T) {
	ctx := context.Background()
	pool, r := erasureRepo(t)
	if err := r.EraseUser(ctx, "user-7f3a91"); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, pool, tombstoneRows)
	m := hmac.New(sha256.New, []byte(tombstoneSecret))
	m.Write([]byte("user-7f3a91"))
	if want := hex.EncodeToString(m.Sum(nil)); !strings.Contains(first, want) {
		t.Errorf("remembered users = %s, want the HMAC-SHA256 %s", first, want)
	}
	if strings.Contains(first, "user-7f3a91") {
		t.Errorf("remembered users hold the raw id: %s", first)
	}
	if err := r.EraseUser(ctx, "user-7f3a91"); err != nil {
		t.Fatalf("repeated erasure: %v", err)
	}
	if _, err := r.PurgeProcessedEvents(ctx, time.Now().AddDate(20, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, pool, tombstoneRows); got != first {
		t.Errorf("remembered users after a repeated erasure and a purge = %s, want %s", got, first)
	}
}

func TestAFailedErasureRemembersNobody(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	r := store.NewPostgresReferralRepo(pool, store.WithTombstoneSecret(tombstoneSecret))
	seedReferralUser(t, pool, "U")
	execAll(t, openPool(t, db.Owner), `CREATE FUNCTION erasure_fail() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER erasure_fail BEFORE DELETE ON referral_accounts FOR EACH ROW EXECUTE FUNCTION erasure_fail()`)
	if err := r.EraseUser(context.Background(), "U"); err == nil {
		t.Fatal("EraseUser succeeded with a failing delete")
	}
	if got := snapshot(t, pool, tombstoneRows); got != "" {
		t.Errorf("a rolled back erasure left %s", got)
	}
}

func holdRows(t *testing.T, pool *pgxpool.Pool, sql string) (release func()) {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), sql); err != nil {
		t.Fatalf("hold %s: %v", sql, err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return func() { _ = tx.Rollback(context.Background()) }
}

func inBackground(run func() error) chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()
	return done
}

func waitBlockedOrDone(t *testing.T, pool *pgxpool.Pool, blocked int, done chan error) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if len(done) > 0 || count(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE cardinality(pg_blocking_pids(pid)) > 0`) >= blocked {
			return
		}
	}
	t.Fatalf("no %d waiting backends and no result", blocked)
}

func resultOf(t *testing.T, name string, done chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not finish", name)
		return nil
	}
}

var racingEvents = map[string]struct {
	apply func(store.ReferralRepository) error
	hold  string
}{
	"registration": {
		apply: func(r store.ReferralRepository) error { return lateRegistration(r, "ev-1", "U", "") },
		hold:  `INSERT INTO referral_accounts (user_id, registered_at) VALUES ('U', now())`,
	},
	"order": {
		apply: func(r store.ReferralRepository) error { return lateOrder(r, "ev-1", "o1", "U") },
		hold:  `INSERT INTO referral_buyer_orders (buyer_id, first_completed_at) VALUES ('U', now())`,
	},
}

func TestALateEventDuringTheErasureStoresNothing(t *testing.T) {
	for name, tc := range racingEvents {
		t.Run(name, func(t *testing.T) {
			pool, r := erasureRepo(t)
			execAll(t, pool, `INSERT INTO share_links (short_code, target_type, target_id, created_by) VALUES ('s1', 'listing', 'l1', 'U')`)
			release := holdRows(t, pool, `SELECT 1 FROM share_links WHERE short_code = 's1' FOR UPDATE`)
			erasure := inBackground(func() error { return r.EraseUser(context.Background(), "U") })
			waitBlockedOrDone(t, pool, 1, erasure)
			event := inBackground(func() error { return tc.apply(r) })
			waitBlockedOrDone(t, pool, 2, event)
			release()

			if err := resultOf(t, "erasure", erasure); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}
			if err := resultOf(t, "event", event); err == nil {
				t.Error("the late event was applied, want the erased refusal")
			}
			if got := rowsOf(t, pool, "U"); got != "" {
				t.Errorf("rows of the erased user: %s", got)
			}
		})
	}
}

func TestAnErasureDuringAnEventRemovesWhatTheEventStored(t *testing.T) {
	for name, tc := range racingEvents {
		t.Run(name, func(t *testing.T) {
			pool, r := erasureRepo(t)
			release := holdRows(t, pool, tc.hold)
			event := inBackground(func() error { return tc.apply(r) })
			waitBlockedOrDone(t, pool, 1, event)
			erasure := inBackground(func() error { return r.EraseUser(context.Background(), "U") })
			waitBlockedOrDone(t, pool, 2, erasure)
			release()

			if err := resultOf(t, "event", event); err != nil {
				t.Fatalf("event: %v", err)
			}
			if err := resultOf(t, "erasure", erasure); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}
			if got := rowsOf(t, pool, "U"); got != "" {
				t.Errorf("rows of the erased user: %s", got)
			}
		})
	}
}
