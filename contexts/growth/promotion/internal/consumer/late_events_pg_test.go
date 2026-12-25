package consumer_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
)

const tombstoneSecret = "consumer-test-secret"

func newErasureEnv(t *testing.T) (*env, consume.Handler) {
	t.Helper()
	e := newEnv(t)
	e.cfg.TombstoneSecret = tombstoneSecret
	e.identity = consumer.NewIdentityHandler(e.pool, e.cfg)
	e.referral = consumer.NewReferralHandler(e.pool, e.cfg)
	return e, consumer.NewErasureHandler(e.pool, e.cfg)
}

func mustErase(t *testing.T, h consume.Handler, eventID, user string) {
	t.Helper()
	if err := h(context.Background(), erasedRecord(t, eventID, user)); err != nil {
		t.Fatalf("UserErased(%s): %v", user, err)
	}
}

func usableVouchers(t *testing.T, e *env, user string) int {
	t.Helper()
	return count(t, e.pool, `SELECT count(*) FROM vouchers WHERE owner_user_id = $1 AND active`, user)
}

func (e *env) requireErased(t *testing.T, user string) {
	t.Helper()
	if n := usableVouchers(t, e, user); n != 0 {
		t.Errorf("%s holds %d usable vouchers after the erasure, want 0", user, n)
	}
	if n := stateRows(t, e, user); n != 0 {
		t.Errorf("%s has %d voucher state rows after the erasure, want 0", user, n)
	}
}

func tombstoneRows(t *testing.T, e *env) string {
	t.Helper()
	var rows string
	err := e.pool.QueryRow(context.Background(),
		`SELECT COALESCE(string_agg(row_to_json(u)::text, ',' ORDER BY user_hmac), '') FROM promotion_erased_users u`).Scan(&rows)
	if err != nil {
		t.Fatalf("read the remembered users: %v", err)
	}
	return rows
}

func TestLateEventsOfAnErasedUserCreateNothing(t *testing.T) {
	e, erase := newErasureEnv(t)

	mustErase(t, erase, "er-1", "never-seen")
	e.mustRegister(t, "never-seen", "")

	e.mustRegister(t, "invited", "CODE1")
	mustErase(t, erase, "er-2", "invited")
	e.mustVerdict(t, typeAttributed, "invited")
	e.mustRegister(t, "invited", "CODE1")

	mustErase(t, erase, "er-3", "timed-out")
	e.mustRegister(t, "timed-out", "CODE1")
	e.mustRegister(t, "still-here", "")
	e.at(t0.Add(2 * verdictTimeout))
	if _, err := e.sweeper.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}

	for _, user := range []string{"never-seen", "invited", "timed-out"} {
		e.requireErased(t, user)
	}
	e.requireOne(t, "still-here", 20000)
}

func TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry(t *testing.T) {
	e, erase := newErasureEnv(t)
	mustErase(t, erase, "er-1", "user-7f3a91")
	first := tombstoneRows(t, e)

	m := hmac.New(sha256.New, []byte(tombstoneSecret))
	m.Write([]byte("user-7f3a91"))
	if want := hex.EncodeToString(m.Sum(nil)); !strings.Contains(first, want) {
		t.Errorf("remembered users = %s, want the HMAC-SHA256 %s", first, want)
	}
	if strings.Contains(first, "user-7f3a91") {
		t.Errorf("remembered users hold the raw id: %s", first)
	}

	e.at(t0.Add(time.Hour))
	mustErase(t, erase, "er-1", "user-7f3a91")
	mustErase(t, erase, "er-2", "user-7f3a91")
	if _, err := consumer.Purge(context.Background(), e.pool, t0.AddDate(20, 0, 0)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if got := tombstoneRows(t, e); got != first {
		t.Errorf("remembered users after a repeated erasure and a purge = %s, want %s", got, first)
	}
}

func TestAFailedErasureRemembersNobody(t *testing.T) {
	e, erase := newErasureEnv(t)
	e.mustRegister(t, "user-1", "CODE1")
	if _, err := e.pool.Exec(context.Background(), `CREATE FUNCTION erasure_fail() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql;
CREATE TRIGGER erasure_fail BEFORE DELETE ON new_user_voucher_state FOR EACH ROW EXECUTE FUNCTION erasure_fail();`); err != nil {
		t.Fatalf("install failure: %v", err)
	}
	if err := erase(context.Background(), erasedRecord(t, "er-1", "user-1")); err == nil || isPermanent(err) {
		t.Fatalf("UserErased = %v, want the store error for a retry", err)
	}
	if got := tombstoneRows(t, e); got != "" {
		t.Errorf("a rolled back erasure left %s", got)
	}
}

func TestASkippedEventIsLoggedWithoutTheUser(t *testing.T) {
	var logs bytes.Buffer
	e, erase := newErasureEnv(t)
	mustErase(t, erase, "er-1", "user-7f3a91")
	e.cfg.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	e.identity = consumer.NewIdentityHandler(e.pool, e.cfg)
	e.mustRegister(t, "user-7f3a91", "")
	if !strings.Contains(logs.String(), "event of an erased user skipped") || !strings.Contains(logs.String(), typeUserRegistered) {
		t.Errorf("logs = %s, want the skipped event with its type", logs.String())
	}
	m := hmac.New(sha256.New, []byte(tombstoneSecret))
	m.Write([]byte("user-7f3a91"))
	for _, private := range []string{"user-7f3a91", hex.EncodeToString(m.Sum(nil))} {
		if strings.Contains(logs.String(), private) {
			t.Errorf("logs hold %s: %s", private, logs.String())
		}
	}
}

func (e *env) hold(t *testing.T, sql string, args ...any) (release func()) {
	t.Helper()
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("hold %s: %v", sql, err)
	}
	done := false
	release = func() {
		if !done {
			done = true
			_ = tx.Rollback(context.Background())
		}
	}
	t.Cleanup(release)
	return release
}

func async(run func() error) chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()
	return done
}

func (e *env) waitBlockedOrDone(t *testing.T, blocked int, done chan error) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if len(done) > 0 {
			return
		}
		n := count(t, e.pool, `SELECT count(*) FROM pg_stat_activity WHERE cardinality(pg_blocking_pids(pid)) > 0`)
		if n >= blocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %d waiting backends and no result", blocked)
}

func finish(t *testing.T, name string, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%s did not finish", name)
	}
}

func TestALateEventDuringTheErasureCreatesNothing(t *testing.T) {
	for name, late := range map[string]func(*testing.T, *env) consume.Record{
		"registration": func(t *testing.T, _ *env) consume.Record { return registeredRecord(t, "late", "user-1", "") },
		"verdict":      func(t *testing.T, _ *env) consume.Record { return verdictRecord(t, "late", typeAttributed, "user-1") },
	} {
		t.Run(name, func(t *testing.T) {
			e, erase := newErasureEnv(t)
			if _, err := e.pool.Exec(context.Background(), `INSERT INTO ad_campaigns (id, seller_id, listing_id) VALUES ('c1', 'user-1', 'l1')`); err != nil {
				t.Fatal(err)
			}
			release := e.hold(t, `SELECT 1 FROM ad_campaigns WHERE id = 'c1' FOR UPDATE`)
			erasure := async(func() error { return erase(context.Background(), erasedRecord(t, "er-1", "user-1")) })
			e.waitBlockedOrDone(t, 1, erasure)

			handler := e.identity
			if name == "verdict" {
				handler = e.referral
			}
			rec := late(t, e)
			event := async(func() error { return handler(context.Background(), rec) })
			e.waitBlockedOrDone(t, 2, event)
			release()

			finish(t, "erasure", erasure)
			finish(t, "late event", event)
			e.requireErased(t, "user-1")
		})
	}
}

func TestAnErasureDuringAnEventRemovesWhatTheEventStored(t *testing.T) {
	e, erase := newErasureEnv(t)
	release := e.hold(t, `INSERT INTO new_user_voucher_state (user_id, updated_at) VALUES ('user-1', now())`)
	event := async(func() error { return e.identity(context.Background(), registeredRecord(t, "reg-1", "user-1", "")) })
	e.waitBlockedOrDone(t, 1, event)
	erasure := async(func() error { return erase(context.Background(), erasedRecord(t, "er-1", "user-1")) })
	e.waitBlockedOrDone(t, 2, erasure)
	release()

	finish(t, "event", event)
	finish(t, "erasure", erasure)
	e.requireErased(t, "user-1")
}

func TestAnErasureDuringTheVerdictSweepLeavesNoUsableVoucher(t *testing.T) {
	e, erase := newErasureEnv(t)
	e.mustRegister(t, "user-1", "CODE1")
	e.at(t0.Add(time.Second))
	e.mustRegister(t, "user-2", "CODE1")
	e.at(t0.Add(2 * verdictTimeout))
	release := e.hold(t, `INSERT INTO vouchers (id, code, kind, owner_user_id) VALUES ('held', 'HELD', 2, 'user-2')`)
	sweep := async(func() error { _, err := e.sweeper.Sweep(context.Background()); return err })
	e.waitBlockedOrDone(t, 1, sweep)
	erasure := async(func() error { return erase(context.Background(), erasedRecord(t, "er-1", "user-1")) })
	e.waitBlockedOrDone(t, 2, erasure)
	release()

	finish(t, "sweep", sweep)
	finish(t, "erasure", erasure)
	e.requireErased(t, "user-1")
	e.requireOne(t, "user-2", 20000)
}
