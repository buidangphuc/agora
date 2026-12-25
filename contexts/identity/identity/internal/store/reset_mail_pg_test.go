package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const resetTTL = 15 * time.Minute

var resetCap = store.MailCap{Window: time.Hour, Max: 3}

func resetMail(id string, at time.Time) store.NewAccountMail {
	m := newMail(id, at)
	m.ExpiresAt = at.Add(resetTTL)
	return m
}

func confirmAddress(t testing.TB, pool *pgxpool.Pool, user, email string) {
	t.Helper()
	execAll(t, pool, `UPDATE users SET email = $2, email_verified_at = $3 WHERE id = $1`, user, email, mailNow)
}

func resetEnv(t testing.TB, user string) (*pgxpool.Pool, *store.PostgresUserRepository) {
	t.Helper()
	pool, repo := mailEnv(t, user)
	confirmAddress(t, pool, user, user+"@example.com")
	return pool, repo
}

func askReset(t testing.TB, repo *store.PostgresUserRepository, username, mailID string, at time.Time) {
	t.Helper()
	if err := repo.CreateResetMail(context.Background(), store.LoginID{Phone: username}, resetMail(mailID, at), resetCap); err != nil {
		t.Fatalf("CreateResetMail(%s, %s): %v", username, mailID, err)
	}
}

func resetWith(repo *store.PostgresUserRepository, hash string, at time.Time) error {
	return repo.ResetPassword(context.Background(), hash, "new", at, revokeEnqueue)
}

func wantIssueRefused(t testing.TB, repo *store.PostgresUserRepository, name, mailID string, at time.Time) {
	t.Helper()
	if _, err := repo.IssueAccountMail(context.Background(), mailID, "h-"+name, at); !errors.Is(err, store.ErrMailNotDeliverable) {
		t.Fatalf("%s: err = %v, want ErrMailNotDeliverable", name, err)
	}
	if _, err := repo.GetResetToken(context.Background(), "h-"+name); !errors.Is(err, store.ErrTokenNotFound) {
		t.Fatalf("%s: token = %v, want none stored", name, err)
	}
}

// Scenario: Password reset: The mailed token has the expiry of the mail and resets the password once
func TestIssuedResetMailCarriesOneToken(t *testing.T) {
	pool, repo := resetEnv(t, "u-1")
	askReset(t, repo, "u-1", "m-1", mailNow)
	got, err := repo.IssueAccountMail(context.Background(), "m-1", "h-1", mailNow.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != "u-1" || got.Purpose != "RESET_PASSWORD" || got.Address != "u-1@example.com" || !got.ExpiresAt.Equal(mailNow.Add(resetTTL)) {
		t.Fatalf("issued = %+v", got)
	}
	tok, err := repo.GetResetToken(context.Background(), "h-1")
	if err != nil || tok.UserID != "u-1" || tok.Used || !tok.ExpiresAt.Equal(mailNow.Add(resetTTL)) {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM account_mails WHERE token_hash IS NOT NULL`); n != 0 {
		t.Fatal("the reset token is stored as a confirmation token")
	}
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); !errors.Is(err, store.ErrMailTokenInvalid) {
		t.Fatalf("ConfirmEmail with a reset token = %v, want ErrMailTokenInvalid", err)
	}
	if err := resetWith(repo, "h-1", mailNow.Add(resetTTL+time.Second)); !errors.Is(err, store.ErrTokenExpired) {
		t.Fatalf("after the expiry of the mail: %v, want ErrTokenExpired", err)
	}
	if err := resetWith(repo, "h-1", mailNow.Add(resetTTL)); err != nil {
		t.Fatal(err)
	}
	if err := resetWith(repo, "h-1", mailNow.Add(resetTTL)); !errors.Is(err, store.ErrTokenAlreadyUsed) {
		t.Fatalf("second use: %v, want ErrTokenAlreadyUsed", err)
	}
}

// Scenario: Password reset: A second delivery of one mail replaces its token and never revives a used one
func TestIssueResetMailAgainReplacesTheToken(t *testing.T) {
	pool, repo := resetEnv(t, "u-again")
	askReset(t, repo, "u-again", "m-1", mailNow)
	askReset(t, repo, "u-again", "m-2", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	issue(t, repo, "m-1", "h-2", mailNow)
	issue(t, repo, "m-2", "h-3", mailNow)
	if err := resetWith(repo, "h-1", mailNow); !errors.Is(err, store.ErrTokenNotFound) {
		t.Fatalf("replaced token: %v, want ErrTokenNotFound", err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM password_reset_tokens WHERE NOT used`); n != 2 {
		t.Fatalf("live tokens = %d, want one per mail", n)
	}
	if err := resetWith(repo, "h-2", mailNow); err != nil {
		t.Fatal(err)
	}
	wantIssueRefused(t, repo, "used", "m-1", mailNow)
	if err := resetWith(repo, "h-2", mailNow); !errors.Is(err, store.ErrTokenAlreadyUsed) {
		t.Fatalf("the used token after a third delivery: %v, want ErrTokenAlreadyUsed", err)
	}
}

// Scenario: Password reset: A reset mail that is no longer valid is not deliverable
func TestIssueResetMailNotDeliverable(t *testing.T) {
	pool, repo := resetEnv(t, "u-nd")
	askReset(t, repo, "u-nd", "m-1", mailNow)
	wantIssueRefused(t, repo, "expired", "m-1", mailNow.Add(resetTTL))
	execAll(t, pool, `UPDATE users SET email = NULL, email_verified_at = NULL, pending_email = 'pending@example.com' WHERE id = 'u-nd'`)
	wantIssueRefused(t, repo, "unconfirmed", "m-1", mailNow)
	confirmAddress(t, pool, "u-nd", "an@example.com")
	execAll(t, pool, `UPDATE users SET status = 'deleted' WHERE id = 'u-nd'`)
	wantIssueRefused(t, repo, "deleted", "m-1", mailNow)
}

// Scenario: Password reset: The mail goes to the address that is confirmed at that moment
func TestIssueResetMailReadsTheConfirmedAddress(t *testing.T) {
	pool, repo := resetEnv(t, "u-addr")
	askReset(t, repo, "u-addr", "m-1", mailNow)
	setPending(t, repo, "u-addr", "thief@example.com", "m-2", mailNow)
	for _, want := range []string{"u-addr@example.com", "moved@example.com"} {
		confirmAddress(t, pool, "u-addr", want)
		got, err := repo.IssueAccountMail(context.Background(), "m-1", "h-"+want, mailNow)
		if err != nil || got.Address != want {
			t.Fatalf("address = %q, %v, want %q", got.Address, err, want)
		}
	}
}

// Scenario: Password reset: A successful reset ends the links that are still on their way
func TestResetPasswordEndsUnsentResetMails(t *testing.T) {
	pool, repo := resetEnv(t, "u-done")
	seedUser(t, pool, "u-other", "'{buyer}'")
	confirmAddress(t, pool, "u-other", "other@example.com")
	askReset(t, repo, "u-done", "m-1", mailNow)
	askReset(t, repo, "u-done", "m-2", mailNow)
	askReset(t, repo, "u-other", "m-3", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	if err := resetWith(repo, "h-1", mailNow); err != nil {
		t.Fatal(err)
	}
	wantIssueRefused(t, repo, "late", "m-2", mailNow)
	issue(t, repo, "m-3", "h-3", mailNow)
	if err := resetWith(repo, "h-3", mailNow); err != nil {
		t.Fatalf("the link of another user: %v", err)
	}
}

// Scenario: Password reset: A password change ends every reset link of the user
func TestUpdatePasswordEndsResetLinks(t *testing.T) {
	pool, repo := resetEnv(t, "u-change")
	seedUser(t, pool, "u-other", "'{buyer}'")
	confirmAddress(t, pool, "u-other", "other@example.com")
	askReset(t, repo, "u-change", "m-1", mailNow)
	askReset(t, repo, "u-change", "m-2", mailNow)
	askReset(t, repo, "u-other", "m-3", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	issue(t, repo, "m-3", "h-3", mailNow)
	if err := repo.UpdatePassword(context.Background(), "u-change", "hash", "owner-hash", "", revokeEnqueue); err != nil {
		t.Fatal(err)
	}
	if err := resetWith(repo, "h-1", mailNow); !errors.Is(err, store.ErrTokenAlreadyUsed) {
		t.Fatalf("the link from before the change: %v, want ErrTokenAlreadyUsed", err)
	}
	wantIssueRefused(t, repo, "late", "m-2", mailNow)
	if got := pwHashOf(t, pool, "u-change"); got != "owner-hash" {
		t.Fatalf("hash = %q, want the one of the change", got)
	}
	if err := resetWith(repo, "h-3", mailNow); err != nil {
		t.Fatalf("the link of another user: %v", err)
	}
}

// Scenario: Password reset: Only an account with a confirmed address gets a mail
func TestCreateResetMailSkipsIneligibleAccounts(t *testing.T) {
	pool, repo := resetEnv(t, "u-deleted")
	execAll(t, pool, `UPDATE users SET status = 'deleted' WHERE id = 'u-deleted'`)
	seedUser(t, pool, "u-none", "'{buyer}'")
	seedUser(t, pool, "u-pending", "'{buyer}'")
	execAll(t, pool, `UPDATE users SET pending_email = 'p@example.com' WHERE id = 'u-pending'`)
	for _, name := range []string{"nobody", "u-deleted", "u-none", "u-pending"} {
		if err := repo.CreateResetMail(context.Background(), store.LoginID{Phone: name}, resetMail("m-"+name, mailNow), resetCap); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
	if n := intOf(t, pool, `SELECT (SELECT count(*) FROM account_mails) + (SELECT count(*) FROM identity_outbox_events)`); n != 0 {
		t.Fatalf("mails and events = %d, want 0", n)
	}
	for _, status := range []string{"active", "restricted", "suspended", "banned"} {
		seedUser(t, pool, "u-"+status, "'{buyer}'")
		confirmAddress(t, pool, "u-"+status, status+"@example.com")
		execAll(t, pool, `UPDATE users SET status = $1 WHERE id = $2`, status, "u-"+status)
		askReset(t, repo, "u-"+status, "m-"+status, mailNow)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events WHERE event_type = $1`, evAccountMail); n != 4 {
		t.Fatalf("mail events = %d, want 4", n)
	}
}

func TestCreateResetMailRollsBackWhenEnqueueFails(t *testing.T) {
	pool, repo := resetEnv(t, "u-rb")
	bad := resetMail("m-1", mailNow)
	bad.Enqueue = failingMailEnqueue
	if err := repo.CreateResetMail(context.Background(), store.LoginID{Phone: "u-rb"}, bad, resetCap); err == nil || errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v, want the enqueue failure", err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM account_mails`); n != 0 {
		t.Fatalf("mails = %d, want 0", n)
	}
}

// Scenario: Password reset: A user gets at most three reset mails in an hour
func TestResetMailCapHoldsForConcurrentRequests(t *testing.T) {
	pool, repo := resetEnv(t, "u-cap")
	for i := range 3 {
		execAll(t, pool, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ($1, 'u-cap', 'VERIFY_EMAIL', $2, $2)`, fmt.Sprintf("v-%d", i), mailNow)
	}
	var created, refused atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			switch err := repo.CreateResetMail(context.Background(), store.LoginID{Phone: "u-cap"}, resetMail(fmt.Sprintf("m-%d", i), mailNow), resetCap); {
			case err == nil:
				created.Add(1)
			case errors.Is(err, store.ErrMailCapReached):
				refused.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()
	if created.Load() != 3 || refused.Load() != 5 {
		t.Fatalf("created %d, refused %d, want 3 and 5", created.Load(), refused.Load())
	}
	if n := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events`); n != 3 {
		t.Fatalf("events = %d, want 3", n)
	}
}

// Scenario: Password reset: A user gets at most three reset mails in an hour
func TestResetMailCapCountsASlidingHour_Property(t *testing.T) {
	limitRapid(t, 30, 30)
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	run := 0
	rapid.Check(t, func(t *rapid.T) {
		run++
		user := fmt.Sprintf("u-slide-%d", run)
		seedPropertyUsers(context.Background(), t, pool, []string{user})
		if _, err := pool.Exec(context.Background(), `UPDATE users SET email = id || '@example.com', email_verified_at = now() WHERE id = $1`, user); err != nil {
			t.Fatal(err)
		}
		now := mailNow
		var sent []time.Time
		for i, gap := range rapid.SliceOfN(rapid.IntRange(0, 40), 1, 12).Draw(t, "minutes between requests") {
			now = now.Add(time.Duration(gap) * time.Minute)
			inWindow := 0
			for _, at := range sent {
				if at.After(now.Add(-time.Hour)) {
					inWindow++
				}
			}
			err := repo.CreateResetMail(context.Background(), store.LoginID{Phone: user}, resetMail(fmt.Sprintf("s-%d-%d", run, i), now), resetCap)
			switch {
			case inWindow >= 3 && !errors.Is(err, store.ErrMailCapReached):
				t.Fatalf("request with %d mails in the hour = %v, want ErrMailCapReached", inWindow, err)
			case inWindow < 3 && err != nil:
				t.Fatalf("request with %d mails in the hour = %v, want a mail", inWindow, err)
			case err == nil:
				sent = append(sent, now)
			}
		}
	})
}
