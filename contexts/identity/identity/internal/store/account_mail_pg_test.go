package store_test

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const evAccountMail = "AccountMailRequested"

var (
	mailNow = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	noCap   = store.MailCap{}
)

func mailEnqueue(m store.AccountMailRequest) (store.OutboxRow, error) {
	return store.OutboxRow{EventID: "evt-" + m.MailID, AggregateID: m.UserID, EventType: evAccountMail, Payload: []byte(m.MailID)}, nil
}

func failingMailEnqueue(store.AccountMailRequest) (store.OutboxRow, error) {
	return store.OutboxRow{}, errors.New("boom")
}

func newMail(id string, at time.Time) store.NewAccountMail {
	return store.NewAccountMail{ID: id, CreatedAt: at, ExpiresAt: at.Add(24 * time.Hour), Enqueue: mailEnqueue}
}

func mailEnv(t testing.TB, user string) (*pgxpool.Pool, *store.PostgresUserRepository) {
	t.Helper()
	pool := latestPool(t)
	seedUser(t, pool, user, "'{buyer}'")
	return pool, store.NewPostgresUserRepository(pool)
}

func setPending(t testing.TB, repo *store.PostgresUserRepository, user, email, mailID string, at time.Time) {
	t.Helper()
	if err := repo.SetPendingEmail(context.Background(), user, "hash", email, newMail(mailID, at), noCap); err != nil {
		t.Fatalf("SetPendingEmail: %v", err)
	}
}

func issue(t testing.TB, repo *store.PostgresUserRepository, mailID, hash string, at time.Time) {
	t.Helper()
	if _, err := repo.IssueAccountMail(context.Background(), mailID, hash, at); err != nil {
		t.Fatalf("IssueAccountMail(%s): %v", mailID, err)
	}
}

func emailsOf(t testing.TB, pool *pgxpool.Pool, user string) (email, pending string, verifiedAt *time.Time) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(email, ''), COALESCE(pending_email, ''), email_verified_at FROM users WHERE id = $1`, user).
		Scan(&email, &pending, &verifiedAt); err != nil {
		t.Fatal(err)
	}
	return email, pending, verifiedAt
}

func wantEmails(t testing.TB, pool *pgxpool.Pool, user, email, pending string) {
	t.Helper()
	gotEmail, gotPending, at := emailsOf(t, pool, user)
	if gotEmail != email || gotPending != pending || (at != nil) != (email != "") {
		t.Fatalf("%s: email %q pending %q verified_at %v, want %q and %q", user, gotEmail, gotPending, at, email, pending)
	}
}

func TestIssueAndConfirmMoveThePendingAddress(t *testing.T) {
	pool, repo := mailEnv(t, "u-1")
	setPending(t, repo, "u-1", "an@example.com", "m-1", mailNow)
	wantEmails(t, pool, "u-1", "", "an@example.com")
	got, err := repo.IssueAccountMail(context.Background(), "m-1", "h-1", mailNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != "u-1" || got.Purpose != store.MailPurposeVerifyEmail || got.Address != "an@example.com" || !got.ExpiresAt.Equal(mailNow.Add(24*time.Hour)) {
		t.Fatalf("issued = %+v", got)
	}
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	wantEmails(t, pool, "u-1", "an@example.com", "")
}

// Scenario: Account email: A password that changed during the call refuses the address
func TestSetPendingEmailRefusesAStalePasswordHash(t *testing.T) {
	pool, repo := mailEnv(t, "u-stale")
	execAll(t, pool, `UPDATE users SET password_hash = 'newer' WHERE id = 'u-stale'`)
	err := repo.SetPendingEmail(context.Background(), "u-stale", "hash", "thief@example.com", newMail("m-1", mailNow), noCap)
	if !errors.Is(err, store.ErrPasswordChanged) {
		t.Fatalf("err = %v, want ErrPasswordChanged", err)
	}
	wantEmails(t, pool, "u-stale", "", "")
	if n := intOf(t, pool, `SELECT (SELECT count(*) FROM account_mails) + (SELECT count(*) FROM identity_outbox_events)`); n != 0 {
		t.Fatalf("mails and events = %d, want 0", n)
	}
	if err := repo.SetPendingEmail(context.Background(), "u-nobody", "hash", "a@example.com", newMail("m-2", mailNow), noCap); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown user: %v, want ErrNotFound", err)
	}
}

// Scenario: Account email: A failing enqueue rolls everything back
func TestAccountMailEnqueueFailureRollsBack(t *testing.T) {
	pool, repo := mailEnv(t, "u-rb")
	setPending(t, repo, "u-rb", "first@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	bad := newMail("m-2", mailNow.Add(time.Hour))
	bad.Enqueue = failingMailEnqueue
	if err := repo.SetPendingEmail(context.Background(), "u-rb", "hash", "second@example.com", bad, noCap); err == nil {
		t.Fatal("expected the enqueue failure")
	}
	if err := repo.RenewPendingEmail(context.Background(), "u-rb", bad, noCap); err == nil {
		t.Fatal("expected the enqueue failure")
	}
	wantEmails(t, pool, "u-rb", "", "first@example.com")
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow.Add(2*time.Hour)); err != nil {
		t.Fatalf("the earlier link must still work: %v", err)
	}

	reg := func(store.Registration) (store.OutboxRow, error) {
		return store.OutboxRow{EventID: "evt-reg", AggregateID: "u-new", EventType: "UserRegistered", Payload: []byte("x")}, nil
	}
	u := store.User{ID: "u-new", Phone: storetest.Phone("newcomer"), PasswordHash: "x", Roles: []string{"buyer"}, PendingEmail: "new@example.com"}
	if _, err := repo.CreateRegisteredWithMail(context.Background(), u, "", []store.ConsentInput{{Purpose: "TERMS", Granted: true, Version: "v", Source: "register"}}, reg, bad); err == nil {
		t.Fatal("expected the enqueue failure")
	}
	if n := intOf(t, pool, `SELECT (SELECT count(*) FROM users WHERE id = 'u-new') + (SELECT count(*) FROM consents) + (SELECT count(*) FROM identity_outbox_events WHERE event_type = 'UserRegistered')`); n != 0 {
		t.Fatalf("rows of the failed registration = %d, want 0", n)
	}
}

// Scenario: Account email: Concurrent confirmations have one winner
func TestConfirmEmailConcurrentCallsHaveOneWinner(t *testing.T) {
	pool, repo := mailEnv(t, "u-race")
	setPending(t, repo, "u-race", "race@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	const n = 8
	var wins, refused atomic.Int32
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); {
			case err == nil:
				wins.Add(1)
			case errors.Is(err, store.ErrMailTokenInvalid):
				refused.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 || refused.Load() != n-1 {
		t.Fatalf("wins %d, refused %d", wins.Load(), refused.Load())
	}
	wantEmails(t, pool, "u-race", "race@example.com", "")
}

// Scenario: Account email: An unknown, used or expired link is refused with one error
func TestConfirmEmailRefusesUnknownUsedAndExpiredLinks(t *testing.T) {
	pool, repo := mailEnv(t, "u-bad")
	setPending(t, repo, "u-bad", "one@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	refuse := func(name, hash string, at time.Time) {
		t.Helper()
		if err := repo.ConfirmEmail(context.Background(), hash, at); !errors.Is(err, store.ErrMailTokenInvalid) {
			t.Fatalf("%s: err = %v, want ErrMailTokenInvalid", name, err)
		}
	}
	refuse("unknown", "h-x", mailNow)
	refuse("at expiry", "h-1", mailNow.Add(24*time.Hour))
	wantEmails(t, pool, "u-bad", "", "one@example.com")
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow.Add(24*time.Hour-time.Second)); err != nil {
		t.Fatalf("one second before expiry: %v", err)
	}
	refuse("used", "h-1", mailNow)
	wantEmails(t, pool, "u-bad", "one@example.com", "")
}

// Scenario: Account email: A link for a replaced address is refused
func TestConfirmEmailRefusesALinkOfAReplacedAddress(t *testing.T) {
	pool, repo := mailEnv(t, "u-rep")
	setPending(t, repo, "u-rep", "first@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	setPending(t, repo, "u-rep", "second@example.com", "m-2", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); !errors.Is(err, store.ErrMailTokenInvalid) {
		t.Fatalf("err = %v, want ErrMailTokenInvalid", err)
	}
	wantEmails(t, pool, "u-rep", "", "second@example.com")
	if _, err := repo.IssueAccountMail(context.Background(), "m-1", "h-3", mailNow); !errors.Is(err, store.ErrMailNotDeliverable) {
		t.Fatalf("the replaced mail: %v, want ErrMailNotDeliverable", err)
	}
	if err := repo.RenewPendingEmail(context.Background(), "u-rep", newMail("m-3", mailNow), noCap); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.IssueAccountMail(context.Background(), "m-2", "h-4", mailNow); !errors.Is(err, store.ErrMailNotDeliverable) {
		t.Fatalf("the mail before a resend: %v, want ErrMailNotDeliverable", err)
	}
	issue(t, repo, "m-3", "h-5", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-5", mailNow); err != nil {
		t.Fatal(err)
	}
	wantEmails(t, pool, "u-rep", "second@example.com", "")
}

// Scenario: Account email: A confirmation ends unused password-reset tokens
func TestConfirmEmailEndsUnusedResetTokens(t *testing.T) {
	pool, repo := mailEnv(t, "u-reset")
	seedUser(t, pool, "u-other", "'{buyer}'")
	seedToken(t, pool, "tok-1", "u-reset", mailNow.Add(time.Hour))
	seedToken(t, pool, "tok-2", "u-other", mailNow.Add(time.Hour))
	setPending(t, repo, "u-reset", "an@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); err != nil {
		t.Fatal(err)
	}
	if err := repo.ResetPassword(context.Background(), "tok-1", "new", mailNow, revokeEnqueue); !errors.Is(err, store.ErrTokenAlreadyUsed) {
		t.Fatalf("reset after the confirmation: %v, want ErrTokenAlreadyUsed", err)
	}
	if err := repo.ResetPassword(context.Background(), "tok-2", "new", mailNow, revokeEnqueue); err != nil {
		t.Fatalf("the token of another user: %v", err)
	}
}

// Scenario: Account email: A second issue replaces the first token
func TestIssueAccountMailAgainReplacesTheToken(t *testing.T) {
	pool, repo := mailEnv(t, "u-again")
	setPending(t, repo, "u-again", "an@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	issue(t, repo, "m-1", "h-2", mailNow.Add(time.Minute))
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow.Add(time.Minute)); !errors.Is(err, store.ErrMailTokenInvalid) {
		t.Fatalf("first token: %v, want ErrMailTokenInvalid", err)
	}
	if err := repo.ConfirmEmail(context.Background(), "h-2", mailNow.Add(time.Minute)); err != nil {
		t.Fatalf("second token: %v", err)
	}
	wantEmails(t, pool, "u-again", "an@example.com", "")
}

// Scenario: Account email: A mail that is no longer valid is not deliverable
// Scenario: Account email: The address of an erased account is gone from both databases
func TestIssueAccountMailNotDeliverable(t *testing.T) {
	pool, repo := mailEnv(t, "u-nd")
	refuse := func(name, mailID string, at time.Time) {
		t.Helper()
		if _, err := repo.IssueAccountMail(context.Background(), mailID, "h-"+name, at); !errors.Is(err, store.ErrMailNotDeliverable) {
			t.Fatalf("%s: err = %v, want ErrMailNotDeliverable", name, err)
		}
		if n := intOf(t, pool, `SELECT count(*) FROM account_mails WHERE token_hash = $1`, "h-"+name); n != 0 {
			t.Fatalf("%s: a token hash was stored", name)
		}
	}
	refuse("unknown", "m-x", mailNow)
	setPending(t, repo, "u-nd", "an@example.com", "m-1", mailNow)
	refuse("expired", "m-1", mailNow.Add(24*time.Hour))
	execAll(t, pool, `UPDATE users SET pending_email = NULL WHERE id = 'u-nd'`)
	refuse("nopending", "m-1", mailNow)
	setPending(t, repo, "u-nd", "an@example.com", "m-2", mailNow)
	refuse("disabled", "m-1", mailNow)
	issue(t, repo, "m-2", "h-2", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-2", mailNow); err != nil {
		t.Fatal(err)
	}
	refuse("used", "m-2", mailNow)
	setPending(t, repo, "u-nd", "other@example.com", "m-3", mailNow)
	execAll(t, pool, `UPDATE users SET status = 'deleted' WHERE id = 'u-nd'`)
	refuse("deleted", "m-3", mailNow)
	markDue(t, pool, "u-nd", mailNow, mailNow)
	execAll(t, pool, `UPDATE users SET status = 'active' WHERE id = 'u-nd'`)
	if _, err := repo.EraseOne(context.Background(), "u-nd", mailNow, revokeEnqueue, userErasedEnqueue("")); err != nil {
		t.Fatal(err)
	}
	refuse("erased", "m-3", mailNow)
}

// Scenario: Account email: Erasure removes the address of that user only
func TestEraseOneRemovesTheEmailAddress(t *testing.T) {
	pool, repo := mailEnv(t, "u-gone")
	seedUser(t, pool, "u-stays", "'{buyer}'")
	for i, u := range []string{"u-gone", "u-stays"} {
		id := fmt.Sprintf("m-%d", i)
		setPending(t, repo, u, u+"@example.com", id, mailNow)
		issue(t, repo, id, "h-"+u, mailNow)
		if err := repo.ConfirmEmail(context.Background(), "h-"+u, mailNow); err != nil {
			t.Fatal(err)
		}
		setPending(t, repo, u, u+"-2@example.com", id+"-b", mailNow)
	}
	markDue(t, pool, "u-gone", mailNow, mailNow)
	if erased, err := repo.EraseOne(context.Background(), "u-gone", mailNow, revokeEnqueue, userErasedEnqueue("")); err != nil || !erased {
		t.Fatalf("EraseOne = %v, %v", erased, err)
	}
	wantEmails(t, pool, "u-gone", "", "")
	if n := intOf(t, pool, `SELECT count(*) FROM account_mails WHERE user_id = 'u-gone'`); n != 0 {
		t.Fatalf("mails of the erased user = %d, want 0", n)
	}
	wantEmails(t, pool, "u-stays", "u-stays@example.com", "u-stays-2@example.com")
	if n := intOf(t, pool, `SELECT count(*) FROM account_mails WHERE user_id = 'u-stays'`); n != 2 {
		t.Fatalf("mails of the other user = %d, want 2", n)
	}
}

// Scenario: Account email: A sweep deletes old mails and reset tokens and keeps the others
func TestPurgeAccountMailsAndResetTokens(t *testing.T) {
	pool, repo := mailEnv(t, "u-purge")
	for i := range 3 {
		execAll(t, pool, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ($1, 'u-purge', 'VERIFY_EMAIL', $2, $2)`, fmt.Sprintf("old-%d", i), mailNow.Add(-25*time.Hour))
		seedToken(t, pool, fmt.Sprintf("old-%d", i), "u-purge", mailNow.Add(-25*time.Hour))
	}
	for id, at := range map[string]time.Time{"recent": mailNow.Add(-23 * time.Hour), "live": mailNow.Add(time.Hour)} {
		execAll(t, pool, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ($1, 'u-purge', 'VERIFY_EMAIL', $2, $2)`, id, at)
		seedToken(t, pool, id, "u-purge", at)
	}
	before := mailNow.Add(-24 * time.Hour)
	for _, purge := range []struct {
		table string
		run   func(context.Context, time.Time, int) (int, error)
	}{{"account_mails", repo.PurgeAccountMails}, {"password_reset_tokens", repo.PurgeResetTokens}} {
		for _, want := range []int{2, 1, 0} {
			if n, err := purge.run(context.Background(), before, 2); err != nil || n != want {
				t.Fatalf("purge %s = %d, %v, want %d", purge.table, n, err, want)
			}
		}
		if n := intOf(t, pool, `SELECT count(*) FROM `+purge.table); n != 2 {
			t.Fatalf("%s rows left = %d, want 2", purge.table, n)
		}
	}
}

func TestExportReadsTheEmailAddresses(t *testing.T) {
	pool, repo := mailEnv(t, "u-exp")
	export := store.NewPostgresExportRepository(pool)
	got, err := export.ExportUserData(context.Background(), "u-exp")
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Account; a.Email != "" || a.PendingEmail != "" || a.EmailVerifiedAt != nil {
		t.Fatalf("account without an address = %+v", a)
	}
	setPending(t, repo, "u-exp", "an@example.com", "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); err != nil {
		t.Fatal(err)
	}
	setPending(t, repo, "u-exp", "binh@example.com", "m-2", mailNow)
	if got, err = export.ExportUserData(context.Background(), "u-exp"); err != nil {
		t.Fatal(err)
	}
	if a := got.Account; a.Email != "an@example.com" || a.PendingEmail != "binh@example.com" || a.EmailVerifiedAt == nil || !a.EmailVerifiedAt.Equal(mailNow) {
		t.Fatalf("exported addresses = %+v", a)
	}
}

func tablesHolding(t testing.TB, pool *pgxpool.Pool, text string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) == 0 {
		t.Fatalf("tables = %v, %v", tables, err)
	}
	var holding []string
	for _, table := range tables {
		var n int
		q := `SELECT count(*) FROM ` + pgx.Identifier{table}.Sanitize() + ` r WHERE strpos(lower(r::text), $1) > 0 OR strpos(lower(r::text), $2) > 0`
		if err := pool.QueryRow(context.Background(), q, text, hex.EncodeToString([]byte(text))).Scan(&n); err != nil {
			t.Fatalf("scan %s: %v", table, err)
		}
		if n > 0 {
			holding = append(holding, table)
		}
	}
	return holding
}

func TestNoTableHoldsTheAddressesOfAnErasedUser(t *testing.T) {
	pool, repo := mailEnv(t, "u-gone")
	const confirmed, pending = "confirmed@example.com", "pending@example.com"
	setPending(t, repo, "u-gone", confirmed, "m-1", mailNow)
	issue(t, repo, "m-1", "h-1", mailNow)
	if err := repo.ConfirmEmail(context.Background(), "h-1", mailNow); err != nil {
		t.Fatal(err)
	}
	setPending(t, repo, "u-gone", pending, "m-2", mailNow)
	for _, address := range []string{confirmed, pending} {
		if len(tablesHolding(t, pool, address)) == 0 {
			t.Fatalf("setup: %s is not stored", address)
		}
	}

	markDue(t, pool, "u-gone", mailNow, mailNow)
	if erased, err := repo.EraseOne(context.Background(), "u-gone", mailNow, revokeEnqueue, userErasedEnqueue("")); err != nil || !erased {
		t.Fatalf("EraseOne = %v, %v", erased, err)
	}
	for _, address := range []string{confirmed, pending} {
		if tables := tablesHolding(t, pool, address); len(tables) != 0 {
			t.Errorf("%s is still in %v", address, tables)
		}
	}
	if n := intOf(t, pool, `SELECT count(*) FROM account_mails WHERE user_id = 'u-gone'`); n != 0 {
		t.Errorf("mails of the erased user = %d, want 0", n)
	}
}
