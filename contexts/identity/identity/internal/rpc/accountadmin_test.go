package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var accNow = time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)

type accAuditCall struct {
	actor, user, status, reason, note string
	until                             *time.Time
}

type accAudit struct {
	mu    sync.Mutex
	calls []accAuditCall
	err   error
}

func (f *accAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var until *time.Time
	if v, ok := ev.Metadata["until"]; ok {
		ut, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return err
		}
		until = &ut
	}
	f.calls = append(f.calls, accAuditCall{ev.ActorID, ev.TargetID, ev.Metadata["status"], ev.Metadata["reason_code"], ev.Metadata["note"], until})
	return f.err
}

func (f *accAudit) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) }

type accEnv struct {
	t       *testing.T
	users   *storetest.InMemoryUserRepository
	sess    *storetest.InMemorySessionRepository
	audit   *accAudit
	svc     *identity.AuthService
	h       *rpc.AccountAdminHandler
	logs    *bytes.Buffer
	adminID string
}

func newAccEnv(t *testing.T) *accEnv {
	t.Helper()
	e := &accEnv{t: t, users: storetest.NewInMemoryUserRepository(), sess: storetest.NewInMemorySessionRepository(), audit: &accAudit{}, logs: &bytes.Buffer{}}
	e.adminID = "admin-1"
	if _, err := e.users.Create(context.Background(), store.User{ID: e.adminID, Phone: storetest.Phone("root"), PasswordHash: "x", Roles: []string{"admin"}}); err != nil {
		t.Fatal(err)
	}
	e.users.AttachSessions(e.sess)
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.svc = newSvcWith(t, e.users, e.sess, e.audit, logger).WithClock(func() time.Time { return accNow })
	e.h = rpc.NewAccountAdminHandler(e.svc, e.users, logger)
	return e
}

// seller registers a seller with one live session and returns its id.
func (e *accEnv) seller(name string) string {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.svc.RegisterAccount(ctx, identity.NewAccount{Phone: storetest.Phone(name), Password: "password123", Role: "seller", DisplayName: name}); err != nil {
		e.t.Fatal(err)
	}
	// Register already issues exactly one live session; no Login here.
	u, err := e.users.GetByLogin(ctx, storetest.Login(name))
	if err != nil {
		e.t.Fatal(err)
	}
	return u.ID
}

func adminCtx(id string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{
		Id: id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER, Scopes: []string{"listing.read", "user.view", "user.set_status", "insight.view", "staff.manage"},
	})
}

func sellerCtx() context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{
		Id: "seller-x", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"listing.read", "listing.write", "identity:read", "identity:write"},
	})
}

func wantCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if status.Code(err) != want {
		t.Fatalf("code = %v (%v), want %v", status.Code(err), err, want)
	}
}

func (e *accEnv) liveSessions(userID string) int {
	e.t.Helper()
	ss, err := e.sess.ListSessions(context.Background(), userID)
	if err != nil {
		e.t.Fatal(err)
	}
	n := 0
	for _, s := range ss {
		if !s.Revoked {
			n++
		}
	}
	return n
}

// User enforcement: Audit down refuses the change
func TestSetUserStatusAuditDownReturnsUnavailable(t *testing.T) {
	for name, auditErr := range map[string]error{
		"error":             errors.New("boom-secret-cause"),
		"deadline exceeded": context.DeadlineExceeded,
	} {
		t.Run(name, func(t *testing.T) {
			e := newAccEnv(t)
			uid := e.seller("victim")
			e.audit.err = auditErr
			until := timestamppb.New(accNow.Add(time.Hour))
			_, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
				UserId: uid, Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Until: until,
			})
			wantCode(t, err, codes.Unavailable)
			if status.Convert(err).Message() != auditx.Message {
				t.Fatalf("message = %q, want %q", status.Convert(err).Message(), auditx.Message)
			}
			if strings.Contains(err.Error(), "boom-secret-cause") {
				t.Fatalf("Unavailable message echoes the cause: %v", err)
			}
			u, _ := e.users.GetByID(context.Background(), uid)
			if u.Status != store.StatusActive {
				t.Fatalf("user status changed to %q", u.Status)
			}
			if got := e.liveSessions(uid); got != 1 {
				t.Fatalf("live sessions = %d, want 1", got)
			}
			if rows := e.sess.OutboxRows(); len(rows) != 0 {
				t.Fatalf("outbox rows = %d, want 0", len(rows))
			}
		})
	}
}

// User enforcement: Invalid input is rejected before any audit
func TestSetUserStatusInvalidInput(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	ok := identityv1.UserStatus_USER_STATUS_RESTRICTED
	future := timestamppb.New(accNow.Add(time.Hour))
	cases := map[string]*identityv1.SetUserStatusRequest{
		"status unspecified":  {UserId: uid, Status: identityv1.UserStatus_USER_STATUS_UNSPECIFIED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM},
		"empty reason":        {UserId: uid, Status: ok},
		"unknown reason":      {UserId: uid, Status: ok, Reason: identityv1.UserStatusReason(99)},
		"employment ended":    {UserId: uid, Status: ok, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_EMPLOYMENT_ENDED},
		"employment restored": {UserId: uid, Status: ok, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_EMPLOYMENT_RESTORED},
		"text reason only":    {UserId: uid, Status: ok, ReasonCode: "scam"}, //nolint:staticcheck
		"note 501 chars":      {UserId: uid, Status: ok, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Note: strings.Repeat("ñ", 501)},
		"empty user id":       {UserId: "", Status: ok, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM},
		"suspended no until":  {UserId: uid, Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM},
		"suspended until now": {UserId: uid, Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Until: timestamppb.New(accNow)},
		"suspended past":      {UserId: uid, Status: identityv1.UserStatus_USER_STATUS_SUSPENDED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Until: timestamppb.New(accNow.Add(-time.Minute))},
		"banned with until":   {UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Until: future},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.SetUserStatus(adminCtx(e.adminID), req)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
	if n := e.audit.count(); n != 0 {
		t.Fatalf("audit calls = %d, want 0", n)
	}
	if u, _ := e.users.GetByID(context.Background(), uid); u.Status != store.StatusActive {
		t.Fatalf("user status changed to %q", u.Status)
	}
}

// User enforcement: Input boundaries are accepted
func TestSetUserStatusInputBoundaries(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	note500 := strings.Repeat("ñ", 500)
	cases := []struct {
		name   string
		status identityv1.UserStatus
		reason identityv1.UserStatusReason
		note   string
		until  *timestamppb.Timestamp
	}{
		{"policy_violation", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_POLICY_VIOLATION, "", nil},
		{"fraud", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_FRAUD, "", nil},
		{"counterfeit", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_COUNTERFEIT, "", nil},
		{"abuse", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_ABUSE, "", nil},
		{"scam", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, "", nil},
		{"spam", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_SPAM, "", nil},
		{"other", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_OTHER, "", nil},
		{"note 500 chars", identityv1.UserStatus_USER_STATUS_RESTRICTED, identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, note500, nil},
		{"until one second ahead", identityv1.UserStatus_USER_STATUS_SUSPENDED, identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, "", timestamppb.New(accNow.Add(time.Second))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := e.audit.count()
			_, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
				UserId: uid, Status: c.status, Reason: c.reason, Note: c.note, Until: c.until,
			})
			if err != nil {
				t.Fatalf("SetUserStatus: %v", err)
			}
			if e.audit.count() != before+1 {
				t.Fatalf("audit calls = %d, want %d", e.audit.count(), before+1)
			}
			last := e.audit.calls[len(e.audit.calls)-1]
			if last.note != c.note || last.reason != enumtext.Of(c.reason) || last.user != uid || last.actor != e.adminID {
				t.Fatalf("audit event = %+v", last)
			}
		})
	}
}

// User enforcement: Non-admin cannot set a status
func TestSetUserStatusRequiresAdminScope(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	req := &identityv1.SetUserStatusRequest{UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM}

	_, err := e.h.SetUserStatus(sellerCtx(), req)
	wantCode(t, err, codes.PermissionDenied)
	_, err = e.h.SetUserStatus(context.Background(), req)
	wantCode(t, err, codes.Unauthenticated)

	invalid := &identityv1.SetUserStatusRequest{UserId: "", Status: identityv1.UserStatus_USER_STATUS_UNSPECIFIED, Reason: identityv1.UserStatusReason(99)}
	_, err = e.h.SetUserStatus(sellerCtx(), invalid)
	wantCode(t, err, codes.PermissionDenied)

	if n := e.audit.count(); n != 0 {
		t.Fatalf("audit calls = %d, want 0", n)
	}
	if rows := e.sess.OutboxRows(); len(rows) != 0 {
		t.Fatalf("outbox rows = %d, want 0", len(rows))
	}
	if u, _ := e.users.GetByID(context.Background(), uid); u.Status != store.StatusActive {
		t.Fatalf("user status changed to %q", u.Status)
	}
}

// User enforcement: Ban writes one audit event and revokes sessions (handler mapping, actor from principal)
func TestSetUserStatusBanMapsResponseAndErrors(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	res, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
		UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetSessionsRevoked() != 1 || res.GetUser().GetId() != uid || res.GetUser().GetStatus() != identityv1.UserStatus_USER_STATUS_BANNED {
		t.Fatalf("response = %v", res)
	}
	if e.audit.count() != 1 || e.audit.calls[0].actor != e.adminID {
		t.Fatalf("audit = %+v", e.audit.calls)
	}

	// Error mapping: unknown user, self, admin target.
	_, err = e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{UserId: "nope", Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM})
	wantCode(t, err, codes.NotFound)
	_, err = e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{UserId: e.adminID, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM})
	wantCode(t, err, codes.FailedPrecondition)
}

// User enforcement: Audit metadata never leaks into logs
func TestSetUserStatusNoteNeverLogged(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	const marker = "NOTE-MARKER-7f3a9"
	if _, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
		UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Note: marker,
	}); err != nil {
		t.Fatal(err)
	}
	// Failure paths log too (audit down); the note must not appear there either.
	e.audit.err = errors.New("down")
	_, _ = e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
		UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM, Note: marker,
	})
	if strings.Contains(e.logs.String(), marker) {
		t.Fatalf("note leaked into logs:\n%s", e.logs.String())
	}
}

// User enforcement: Oversized query is rejected
func TestListUsersQueryTooLong(t *testing.T) {
	e := newAccEnv(t)
	_, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Query: strings.Repeat("a", 65)})
	wantCode(t, err, codes.InvalidArgument)
	if _, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Query: strings.Repeat("a", 64)}); err != nil {
		t.Fatalf("64-byte query must be accepted: %v", err)
	}
}

// User enforcement: Listing never exposes credentials and is not audited
func TestListUsersNoCredentialsNoAudit(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("alice")
	e.seller("alina")
	e.seller("bob")
	stored, _ := e.users.GetByID(context.Background(), uid)
	if stored.PasswordHash == "" {
		t.Fatal("fixture: expected a stored password hash")
	}

	res, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Query: "ali"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GetUsers()) != 2 || res.GetUsers()[0].GetDisplayName() != "alina" || res.GetUsers()[1].GetDisplayName() != "alice" {
		t.Fatalf("users = %v", res.GetUsers())
	}
	if res.GetUsers()[0].GetStatus() != identityv1.UserStatus_USER_STATUS_ACTIVE {
		t.Fatalf("status = %v", res.GetUsers()[0].GetStatus())
	}
	if text := prototext.Format(res); strings.Contains(text, stored.PasswordHash) || strings.Contains(text, stored.Phone[3:]) {
		t.Fatal("the ListUsers response holds a password hash or a phone number")
	}
	if hint := res.GetUsers()[1].GetLoginHint(); hint != "••••••"+stored.Phone[len(stored.Phone)-3:] {
		t.Errorf("login hint = %q", hint)
	}
	if e.audit.count() != 0 {
		t.Fatalf("audit calls = %d, want 0", e.audit.count())
	}
}

// User enforcement: Listing never exposes credentials and is not audited (status filter + paging pass-through)
func TestListUsersStatusFilterAndPaging(t *testing.T) {
	e := newAccEnv(t)
	a := e.seller("u1")
	e.seller("u2")
	e.seller("u3")
	if _, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{UserId: a, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM}); err != nil {
		t.Fatal(err)
	}
	res, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Status: identityv1.UserStatus_USER_STATUS_BANNED})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GetUsers()) != 1 || res.GetUsers()[0].GetId() != a {
		t.Fatalf("banned filter = %v", res.GetUsers())
	}

	p1, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Query: "u", Page: &commonv1.PageRequest{PageSize: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.GetUsers()) != 2 || p1.GetPage().GetNextCursor() == "" {
		t.Fatalf("page 1 = %v", p1)
	}
	p2, err := e.h.ListUsers(adminCtx(e.adminID), &identityv1.ListUsersRequest{Query: "u", Page: &commonv1.PageRequest{PageSize: 2, Cursor: p1.GetPage().GetNextCursor()}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p2.GetUsers()) != 1 || p2.GetPage().GetNextCursor() != "" {
		t.Fatalf("page 2 = %v", p2)
	}
}

// User enforcement: Non-admin cannot list users
func TestListUsersRequiresAdminScope(t *testing.T) {
	e := newAccEnv(t)
	_, err := e.h.ListUsers(sellerCtx(), &identityv1.ListUsersRequest{})
	wantCode(t, err, codes.PermissionDenied)
	_, err = e.h.ListUsers(context.Background(), &identityv1.ListUsersRequest{})
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.h.ListUsers(sellerCtx(), &identityv1.ListUsersRequest{Query: strings.Repeat("a", 65)})
	wantCode(t, err, codes.PermissionDenied)
	if n := e.audit.count(); n != 0 {
		t.Fatalf("audit calls = %d, want 0", n)
	}
}
