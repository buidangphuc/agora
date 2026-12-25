package identity_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const mailPassword = "correct-password"

type mailEnv struct {
	pool *pgxpool.Pool
	svc  *identity.AuthService
	now  *atomic.Pointer[time.Time]
}

func newMailEnv(t *testing.T) *mailEnv {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	users := store.NewPostgresUserRepository(pool)
	e := &mailEnv{pool: pool, now: &atomic.Pointer[time.Time]{}}
	e.at(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	e.svc = newSvc(t, users, store.NewPostgresSessionRepository(pool)).
		WithClock(func() time.Time { return *e.now.Load() }).
		WithAccountMail(users)
	return e
}

func (e *mailEnv) at(now time.Time)            { e.now.Store(&now) }
func (e *mailEnv) advance(d time.Duration)     { e.at(e.now.Load().Add(d)) }
func (e *mailEnv) mails(t *testing.T) int      { return e.count(t, `SELECT count(*) FROM account_mails`) }
func (e *mailEnv) mailEvents(t *testing.T) int { return len(e.requested(t)) }

func (e *mailEnv) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func (e *mailEnv) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func (e *mailEnv) requested(t *testing.T) [][]byte {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT payload FROM identity_outbox_events WHERE event_type = $1 ORDER BY seq`, events.AccountMailRequestedEventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func (e *mailEnv) register(t *testing.T, name, email string) string {
	t.Helper()
	res, err := e.svc.RegisterAccount(context.Background(), identity.NewAccount{Phone: storetest.Phone(name), Password: mailPassword, Role: "buyer", Email: email})
	if err != nil {
		t.Fatalf("Register(%s): %v", name, err)
	}
	return res.UserID
}

func (e *mailEnv) emails(t *testing.T, id string) (email, pending string) {
	t.Helper()
	u, err := e.svc.GetMyAccount(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if (u.Email != "") == u.EmailVerifiedAt.IsZero() {
		t.Fatalf("email %q with verified_at %v", u.Email, u.EmailVerifiedAt)
	}
	return u.Email, u.PendingEmail
}

func (e *mailEnv) newestLink(t *testing.T) string {
	t.Helper()
	all := e.requested(t)
	var env eventsv1.EventEnvelope
	var ev identityv1.AccountMailRequested
	if err := errors.Join(proto.Unmarshal(all[len(all)-1], &env), proto.Unmarshal(env.GetPayload(), &ev)); err != nil {
		t.Fatal(err)
	}
	mail, err := e.svc.IssueAccountMail(context.Background(), ev.GetMailId())
	if err != nil {
		t.Fatalf("IssueAccountMail: %v", err)
	}
	return mail.Token
}

// Scenario: Account email: Registration with an address writes one mail and one event without the address
func TestRegisterWithEmailWritesOneMailAndOneEventWithoutTheAddress(t *testing.T) {
	for _, legal := range []bool{false, true} {
		e := newMailEnv(t)
		version := ""
		if legal {
			version = "v1"
			e.svc.WithLegalVersions([]string{version}, []string{version})
		}
		res, err := e.svc.RegisterAccount(context.Background(), identity.NewAccount{
			Phone: storetest.Phone("an"), Password: mailPassword, Role: "buyer", ReferralCode: "AB12",
			TermsVersion: version, PrivacyVersion: version, Email: "  An.Nguyen@Example.COM ",
		})
		if err != nil {
			t.Fatal(err)
		}
		if email, pending := e.emails(t, res.UserID); email != "" || pending != "An.Nguyen@example.com" {
			t.Fatalf("email %q, pending %q", email, pending)
		}
		if n := e.count(t, `SELECT count(*) FROM account_mails WHERE user_id = $1 AND purpose = 'VERIFY_EMAIL' AND token_hash IS NULL AND used_at IS NULL AND expires_at = created_at + interval '24 hours'`, res.UserID); n != 1 || e.mails(t) != 1 {
			t.Fatalf("open mails = %d of %d, want 1 of 1", n, e.mails(t))
		}
		want := 0
		if legal {
			want = 2
		}
		if n := e.count(t, `SELECT count(*) FROM consents`); n != want {
			t.Fatalf("consents = %d, want %d", n, want)
		}
		if n := e.count(t, `SELECT count(*) FROM identity_outbox_events WHERE event_type = $1`, events.UserRegisteredEventType); n != 1 {
			t.Fatalf("UserRegistered rows = %d, want 1", n)
		}
		all := e.requested(t)
		if len(all) != 1 {
			t.Fatalf("AccountMailRequested rows = %d, want 1", len(all))
		}
		if s := strings.ToLower(string(all[0])); strings.Contains(s, "example") || strings.Contains(s, "nguyen") || strings.Contains(s, "@") {
			t.Fatal("the event contains the address")
		}
		var env eventsv1.EventEnvelope
		var ev identityv1.AccountMailRequested
		if err := errors.Join(proto.Unmarshal(all[0], &env), proto.Unmarshal(env.GetPayload(), &ev)); err != nil {
			t.Fatal(err)
		}
		if env.GetType() != "platform.identity.v1.AccountMailRequested" || ev.GetPurpose() != identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL {
			t.Fatalf("event type %q purpose %v", env.GetType(), ev.GetPurpose())
		}
		if n := e.count(t, `SELECT count(*) FROM account_mails m JOIN identity_outbox_events o ON o.aggregate_id = m.user_id WHERE m.id = $1 AND o.event_type = $2`, ev.GetMailId(), events.AccountMailRequestedEventType); n != 1 {
			t.Fatal("the event does not name the mail, or its key is not the user id")
		}
	}
}

// Scenario: Account email: Registration without an address requests no mail
func TestRegisterWithoutEmailRequestsNoMail(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "")
	if email, pending := e.emails(t, id); email != "" || pending != "" {
		t.Fatalf("email %q, pending %q", email, pending)
	}
	if e.mails(t) != 0 || e.mailEvents(t) != 0 {
		t.Fatalf("mails %d, events %d, want none", e.mails(t), e.mailEvents(t))
	}
}

var invalidEmails = map[string]string{
	"255 characters":      strings.Repeat("a", 60) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 3) + strings.Repeat("c", 11),
	"line break inside":   "an@example.com\r\nBcc: all@example.com",
	"control character":   "an\x00@example.com",
	"white space":         "an nguyen@example.com",
	"second at sign":      "an@example.com@evil.com",
	"no domain dot":       "an@localhost",
	"display name":        "An <an@example.com>",
	"no local part":       "@example.com",
	"no domain":           "an@",
	"non-ASCII":           "ân@example.com",
	"dot at the start":    ".an@example.com",
	"two dots":            "an..nguyen@example.com",
	"hyphen label":        "an@-example.com",
	"empty domain label":  "an@example..com",
	"quoted local part":   `"an"@example.com`,
	"long local part":     strings.Repeat("a", 65) + "@example.com",
	"domain with a comma": "an@example.com,b@example.com",
}

// Scenario: Account email: An invalid address is refused
func TestNormalizeEmail(t *testing.T) {
	longest := strings.Repeat("a", 60) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 3) + strings.Repeat("c", 10)
	if len(longest) != 254 || len(invalidEmails["255 characters"]) != 255 {
		t.Fatalf("fixture lengths %d and %d", len(longest), len(invalidEmails["255 characters"]))
	}
	for in, want := range map[string]string{
		"an@example.com":              "an@example.com",
		" An+shop@Mail.Example.VN\n":  "An+shop@mail.example.vn",
		"a.b_c-d@sub.example-shop.vn": "a.b_c-d@sub.example-shop.vn",
		longest:                       longest,
	} {
		if got, err := identity.NormalizeEmail(in); err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for name, in := range invalidEmails {
		got, err := identity.NormalizeEmail(in)
		var fe *identity.FieldError
		if !errors.As(err, &fe) || fe.Field != "email" || got != "" {
			t.Errorf("%s: NormalizeEmail = %q, %v, want a field error", name, got, err)
		}
	}
}

// Scenario: Account email: An invalid address is refused
func TestInvalidEmailWritesNothing(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "")
	users := e.count(t, `SELECT count(*) FROM users`)
	for name, in := range invalidEmails {
		if _, err := e.svc.RegisterAccount(context.Background(), identity.NewAccount{Phone: storetest.Phone("binh"), Password: mailPassword, Role: "buyer", Email: in}); !errors.Is(err, identity.ErrInvalidInput) {
			t.Errorf("%s: register err = %v, want invalid input", name, err)
		}
		if _, err := e.svc.SetMyEmail(context.Background(), id, in, mailPassword); !errors.Is(err, identity.ErrInvalidInput) {
			t.Errorf("%s: set err = %v, want invalid input", name, err)
		}
	}
	if _, err := e.svc.SetMyEmail(context.Background(), id, "  ", mailPassword); !errors.Is(err, identity.ErrInvalidInput) {
		t.Errorf("empty address: %v, want invalid input", err)
	}
	if n := e.count(t, `SELECT count(*) FROM users`); n != users || e.mails(t) != 0 || e.mailEvents(t) != 0 {
		t.Fatalf("users %d (was %d), mails %d, events %d", n, users, e.mails(t), e.mailEvents(t))
	}
}

// Scenario: Account email: A stolen session without the password cannot change the address
func TestSetMyEmailWithoutThePasswordWritesNothing(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "an@example.com")
	e.advance(time.Hour)
	if _, err := e.svc.SetMyEmail(context.Background(), id, "thief@example.com", "wrong-password"); !errors.Is(err, identity.ErrPasswordMismatch) {
		t.Fatalf("wrong password: %v, want ErrPasswordMismatch", err)
	}
	if _, err := e.svc.SetMyEmail(context.Background(), id, "thief@example.com", ""); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("empty password: %v, want invalid input", err)
	}
	if _, pending := e.emails(t, id); pending != "an@example.com" || e.mails(t) != 1 || e.mailEvents(t) != 1 {
		t.Fatalf("pending %q, mails %d, events %d", pending, e.mails(t), e.mailEvents(t))
	}
}

// Scenario: Account email: The fourth mail in an hour is refused
func TestMailCapPerHour(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "an@example.com")
	e.advance(10 * time.Minute)
	if got, err := e.svc.SetMyEmail(context.Background(), id, "Binh@EXAMPLE.com", mailPassword); err != nil || got != "Binh@example.com" {
		t.Fatalf("second mail = %q, %v", got, err)
	}
	e.advance(10 * time.Minute)
	if err := e.svc.ResendEmailVerification(context.Background(), id); err != nil {
		t.Fatalf("third mail: %v", err)
	}
	e.advance(40*time.Minute - time.Second)
	if err := e.svc.ResendEmailVerification(context.Background(), id); !errors.Is(err, identity.ErrTooManyMails) {
		t.Fatalf("fourth mail by resend: %v, want ErrTooManyMails", err)
	}
	if _, err := e.svc.SetMyEmail(context.Background(), id, "chi@example.com", mailPassword); !errors.Is(err, identity.ErrTooManyMails) {
		t.Fatalf("fourth mail by change: %v, want ErrTooManyMails", err)
	}
	if _, pending := e.emails(t, id); pending != "Binh@example.com" || e.mails(t) != 3 || e.mailEvents(t) != 3 {
		t.Fatalf("pending %q, mails %d, events %d, want no change", pending, e.mails(t), e.mailEvents(t))
	}
	e.advance(time.Second)
	if err := e.svc.ResendEmailVerification(context.Background(), id); err != nil {
		t.Fatalf("one hour after the first mail: %v", err)
	}
}

// Scenario: Account email: A second mail within 60 seconds is refused
func TestMailCapPerMinute(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "an@example.com")
	other := e.register(t, "binh", "")
	e.advance(59 * time.Second)
	if err := e.svc.ResendEmailVerification(context.Background(), id); !errors.Is(err, identity.ErrTooManyMails) {
		t.Fatalf("after 59 s: %v, want ErrTooManyMails", err)
	}
	if _, err := e.svc.SetMyEmail(context.Background(), other, "binh@example.com", mailPassword); err != nil {
		t.Fatalf("the cap of one user stopped another: %v", err)
	}
	e.advance(time.Second)
	var sent atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch err := e.svc.ResendEmailVerification(context.Background(), id); {
			case err == nil:
				sent.Add(1)
			case !errors.Is(err, identity.ErrTooManyMails):
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if sent.Load() != 1 {
		t.Fatalf("concurrent mails sent = %d, want 1", sent.Load())
	}
}

// Scenario: Account email: Resending without a pending address is refused
func TestResendNeedsAPendingAddress(t *testing.T) {
	e := newMailEnv(t)
	id := e.register(t, "an", "")
	if err := e.svc.ResendEmailVerification(context.Background(), id); !errors.Is(err, identity.ErrNoPendingEmail) {
		t.Fatalf("err = %v, want ErrNoPendingEmail", err)
	}
	if e.mails(t) != 0 || e.mailEvents(t) != 0 {
		t.Fatalf("mails %d, events %d, want none", e.mails(t), e.mailEvents(t))
	}
}

// Scenario: Account email: An address set with the old password cannot be confirmed after a password change or reset
func TestNewPasswordCancelsAnUnconfirmedAddress(t *testing.T) {
	ctx := context.Background()
	for name, renew := range map[string]func(*mailEnv, string) error{
		"change": func(e *mailEnv, id string) error {
			return e.svc.ChangePassword(ctx, id, "", mailPassword, "owner-new-password")
		},
		"reset": func(e *mailEnv, id string) error {
			token, err := insertResetToken(ctx, e.pool, id, *e.now.Load())
			if err != nil {
				return err
			}
			return e.svc.ResetPassword(ctx, token, "owner-new-password")
		},
	} {
		e := newMailEnv(t)
		id := e.register(t, "an", "owner@example.com")
		if err := e.svc.ConfirmEmail(ctx, e.newestLink(t)); err != nil {
			t.Fatalf("%s: confirm the owner's address: %v", name, err)
		}
		e.advance(time.Hour)
		if _, err := e.svc.SetMyEmail(ctx, id, "thief@example.com", mailPassword); err != nil {
			t.Fatal(err)
		}
		link := e.newestLink(t)
		if err := renew(e, id); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := e.svc.ConfirmEmail(ctx, link); !errors.Is(err, identity.ErrInvalidMailLink) {
			t.Fatalf("%s: confirm the thief's address: %v, want ErrInvalidMailLink", name, err)
		}
		if email, pending := e.emails(t, id); email != "owner@example.com" || pending != "" {
			t.Fatalf("%s: email %q, pending %q", name, email, pending)
		}
	}
}

func TestLinkTokensAreRandomAndStoredAsHashes(t *testing.T) {
	e := newMailEnv(t)
	e.register(t, "an", "an@example.com")
	first, second := e.newestLink(t), e.newestLink(t)
	shape := regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	if first == second || !shape.MatchString(first) || !shape.MatchString(second) {
		t.Fatalf("tokens %q and %q", first, second)
	}
	if n := e.count(t, `SELECT count(*) FROM account_mails WHERE token_hash IN ($1, $2)`, first, second); n != 0 {
		t.Fatal("a raw token is stored")
	}
}
