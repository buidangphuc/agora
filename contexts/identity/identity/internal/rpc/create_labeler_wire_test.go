package rpc_test

import (
	"bytes"
	"context"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

var otpShape = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

func labelerCtxWith(principalType, scopes string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"x-principal-id", "caller-1", "x-principal-type", principalType, "x-principal-scopes", scopes,
	)), cancel
}

func countUsers(t *testing.T, c identityv1.AccountAdminServiceClient, name string) int {
	t.Helper()
	ctx, cancel := mdCtx("user.view")
	defer cancel()
	resp, err := c.ListUsers(ctx, &identityv1.ListUsersRequest{Query: storetest.Phone(name)})
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	return len(resp.GetUsers())
}

// Admin creates a labeler (over gRPC with staff.manage)
func TestCreateLabelerRPC_AdminCreatesLabeler(t *testing.T) {
	c := startAdminServer(t)
	ctx, cancel := mdCtx("staff.manage")
	defer cancel()
	resp, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("labeler.one")})
	if err != nil {
		t.Fatalf("CreateLabeler: %v", err)
	}
	if resp.GetUserId() == "" {
		t.Fatal("empty user_id")
	}
	if !otpShape.MatchString(resp.GetOneTimePassword()) {
		t.Fatalf("one_time_password %q does not match the pinned shape", resp.GetOneTimePassword())
	}
	if n := countUsers(t, c, "labeler.one"); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
}

// Buyer, Seller, Labeler is denied
func TestCreateLabelerRPC_BuyerSellerLabelerDenied(t *testing.T) {
	cases := map[string]string{
		"buyer":   "listing.read,order.write",
		"seller":  "listing.write,listing.read",
		"labeler": "eval.label",
	}
	for name, scopes := range cases {
		t.Run(name, func(t *testing.T) {
			c := startAdminServer(t)
			ctx, cancel := mdCtx(scopes)
			defer cancel()
			_, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("denied.user")})
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
			}
			if n := countUsers(t, c, "denied.user"); n != 0 {
				t.Fatalf("users = %d, want 0", n)
			}
		})
	}
}

// A user principal is denied
func TestCreateLabelerRPC_UserPrincipalWithoutAdminDenied(t *testing.T) {
	c := startAdminServer(t)
	ctx, cancel := labelerCtxWith("user", "")
	defer cancel()
	_, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("nouser.admin")})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	if n := countUsers(t, c, "nouser.admin"); n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

// Anonymous caller is unauthenticated
func TestCreateLabelerRPC_AnonymousUnauthenticated(t *testing.T) {
	c := startAdminServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("anon.user")})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("code = %v (%v), want Unauthenticated", status.Code(err), err)
	}
	if n := countUsers(t, c, "anon.user"); n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

// Duplicate username is rejected
func TestCreateLabelerRPC_DuplicateUsernameAlreadyExists(t *testing.T) {
	c := startAdminServer(t)
	ctx, cancel := mdCtx("staff.manage")
	defer cancel()
	if _, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("dup.user")}); err != nil {
		t.Fatalf("first CreateLabeler: %v", err)
	}
	resp, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("dup.user")})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v (%v), want AlreadyExists", status.Code(err), err)
	}
	if resp.GetOneTimePassword() != "" {
		t.Fatal("one_time_password returned on duplicate")
	}
	if n := countUsers(t, c, "dup.user"); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
}

// Invalid input is rejected
func TestCreateLabelerRPC_InvalidInputInvalidArgument(t *testing.T) {
	c := startAdminServer(t)
	ctx, cancel := mdCtx("staff.manage")
	defer cancel()
	for _, name := range []string{"", "Bad Name", "ab"} {
		_, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: name})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("identifier %q: code = %v (%v), want InvalidArgument", name, status.Code(err), err)
		}
	}
}

func TestCreateLabelerRPC_ServerLogsOmitOneTimePassword(t *testing.T) {
	out := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(prev) })
	users := storetest.NewInMemoryUserRepository()
	sess := storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	svc := newSvc(t, users, sess)
	c := identityv1.NewAccountAdminServiceClient(startWire(t, rpc.Handlers{Admin: rpc.NewAccountAdminHandler(svc, users, logger)}, logger))

	ctx, cancel := mdCtx("staff.manage")
	defer cancel()
	resp, err := c.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("quiet.labeler")})
	if err != nil {
		t.Fatalf("CreateLabeler: %v", err)
	}
	testkit.Eventually(t, 5*time.Second, func() bool { return strings.Contains(out.String(), "CreateLabeler") })
	if strings.Contains(out.String(), resp.GetOneTimePassword()) {
		t.Fatal("a server log line carries the one-time password")
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
