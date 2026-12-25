package rpc_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/token"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

// testSigner builds an RS256 signer from a throwaway RSA keypair (ADR-0006).
func testSigner(t *testing.T) *token.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	s, err := token.NewSigner(string(pemBytes), "test-kid")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	return s
}

type nopAudit struct{}

func (nopAudit) WriteAuditEvent(context.Context, auditx.Event) error { return nil }

var testRefreshKey = []byte("test-refresh-token-hmac-secret-0001")

func newGate(w auditx.Writer, logger *slog.Logger) *auditx.Gate {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return auditx.NewGate(w, logger)
}

func newSvcWith(t *testing.T, users store.UserRepository, sessions store.SessionRepository, w auditx.Writer, logger *slog.Logger) *identity.AuthService {
	t.Helper()
	svc, err := identity.NewAuthService(users, sessions, testSigner(t), time.Hour, testRefreshKey, newGate(w, logger))
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	return svc
}

func newSvc(t *testing.T, users store.UserRepository, sessions store.SessionRepository) *identity.AuthService {
	t.Helper()
	return newSvcWith(t, users, sessions, nopAudit{}, nil)
}

func newMemSvc(t *testing.T) *identity.AuthService {
	t.Helper()
	return newSvc(t, storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository())
}

func withPrincipal(ctx context.Context, p *commonv1.Principal) context.Context {
	typ := auth.TypeAnonymous
	switch p.GetType() {
	case commonv1.PrincipalType_PRINCIPAL_TYPE_USER:
		typ = auth.TypeUser
	case commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE:
		typ = auth.TypeService
	}
	return auth.WithPrincipal(ctx, auth.Principal{ID: p.GetId(), Type: typ, Scopes: p.GetScopes()})
}

func userPrincipal(id string) *commonv1.Principal {
	return &commonv1.Principal{Id: id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER}
}

func TestChangePassword_PrincipalGate(t *testing.T) {
	svc := newMemSvc(t)
	h := rpc.NewAuthHandler(svc)
	bg := context.Background()

	victim, err := h.Register(bg, &identityv1.RegisterRequest{Phone: storetest.Phone("victim"), Password: "victimpass1", Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := h.Register(bg, &identityv1.RegisterRequest{Phone: storetest.Phone("attacker"), Password: "attackerpass1", Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	victimLogin := func(pw string) error {
		_, err := h.Login(bg, &identityv1.LoginRequest{Identifier: storetest.Phone("victim"), Password: pw})
		return err
	}

	t.Run("anonymous denied", func(t *testing.T) {
		_, err := h.ChangePassword(bg, &identityv1.ChangePasswordRequest{UserId: victim.Result.Principal.Id, OldPassword: "victimpass1", NewPassword: "hacked-pass"})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("want Unauthenticated, got %v", err)
		}
		anon := withPrincipal(bg, &commonv1.Principal{Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS})
		_, err = h.ChangePassword(anon, &identityv1.ChangePasswordRequest{UserId: victim.Result.Principal.Id, OldPassword: "victimpass1", NewPassword: "hacked-pass"})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("anonymous principal: want Unauthenticated, got %v", err)
		}
	})

	t.Run("service principal denied", func(t *testing.T) {
		ctx := withPrincipal(bg, &commonv1.Principal{Id: "svc-x", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE})
		_, err := h.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: "victimpass1", NewPassword: "hacked-pass"})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})

	t.Run("body user_id of another user is ignored", func(t *testing.T) {
		ctx := withPrincipal(bg, userPrincipal(attacker.Result.Principal.Id))
		// Attacker knows the victim's old password but targets via body user_id:
		// the call applies to the attacker (whose old password differs) and fails.
		_, err := h.ChangePassword(ctx, &identityv1.ChangePasswordRequest{UserId: victim.Result.Principal.Id, OldPassword: "victimpass1", NewPassword: "hacked-pass"})
		if status.Code(err) != codes.PermissionDenied || identityReasons(t, err)[0] != "CURRENT_PASSWORD_WRONG" {
			t.Fatalf("want CURRENT_PASSWORD_WRONG (old password checked against principal), got %v", err)
		}
		if err := victimLogin("victimpass1"); err != nil {
			t.Fatalf("victim password must be unchanged: %v", err)
		}
		// With the attacker's own old password it changes the attacker, not the victim.
		if _, err := h.ChangePassword(ctx, &identityv1.ChangePasswordRequest{UserId: victim.Result.Principal.Id, OldPassword: "attackerpass1", NewPassword: "attacker-new1"}); err != nil {
			t.Fatal(err)
		}
		if err := victimLogin("victimpass1"); err != nil {
			t.Fatalf("victim password must be unchanged: %v", err)
		}
	})

	t.Run("owner allowed", func(t *testing.T) {
		ctx := withPrincipal(bg, userPrincipal(victim.Result.Principal.Id))
		if _, err := h.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: "victimpass1", NewPassword: "victimpass2"}); err != nil {
			t.Fatal(err)
		}
		if err := victimLogin("victimpass2"); err != nil {
			t.Fatalf("login with new password: %v", err)
		}
	})
}

func TestAuthHandler(t *testing.T) {
	users := storetest.NewInMemoryUserRepository()
	h := rpc.NewAuthHandler(newSvc(t, users, storetest.NewInMemorySessionRepository()))
	ctx := context.Background()

	t.Run("Register handler", func(t *testing.T) {
		res, err := h.Register(ctx, &identityv1.RegisterRequest{
			Phone:    storetest.Phone("handler_user"),
			Password: "password123",
			Role:     "buyer",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Result.GetPrincipal().GetId() == "" {
			t.Error("no user id")
		}
	})

	t.Run("Login handler", func(t *testing.T) {
		res, err := h.Login(ctx, &identityv1.LoginRequest{
			Identifier: storetest.Phone("handler_user"),
			Password:   "password123",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Result.GetPrincipal().GetId() == "" {
			t.Error("no user id")
		}
	})

	t.Run("ChangePassword handler", func(t *testing.T) {
		reg, err := h.Register(ctx, &identityv1.RegisterRequest{
			Phone:    storetest.Phone("cp_handler_user"),
			Password: "oldpassword123",
			Role:     "buyer",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		cpRes, err := h.ChangePassword(withPrincipal(ctx, userPrincipal(reg.Result.Principal.Id)), &identityv1.ChangePasswordRequest{
			OldPassword: "oldpassword123",
			NewPassword: "newpassword456",
		})
		if err != nil {
			t.Fatalf("unexpected error changing password: %v", err)
		}
		if !cpRes.Success {
			t.Errorf("expected success to be true")
		}

		// Login with new password
		loginRes, err := h.Login(ctx, &identityv1.LoginRequest{
			Identifier: storetest.Phone("cp_handler_user"),
			Password:   "newpassword456",
		})
		if err != nil {
			t.Fatalf("unexpected error logging in with new password: %v", err)
		}
		if loginRes.Result.GetPrincipal().GetId() == "" {
			t.Error("no user id")
		}
	})

	t.Run("ResetPassword handler", func(t *testing.T) {
		registered, err := h.Register(ctx, &identityv1.RegisterRequest{
			Phone:    storetest.Phone("reset_handler_user"),
			Password: "initialpassword123",
			Role:     "buyer",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		resetRes, err := h.ResetPassword(ctx, &identityv1.ResetPasswordRequest{
			Token:       mintResetToken(t, users, registered.GetResult().GetPrincipal().GetId()),
			NewPassword: "newlyresetpassword999",
		})
		if err != nil {
			t.Fatalf("unexpected error resetting password: %v", err)
		}
		if !resetRes.Success {
			t.Errorf("expected success to be true")
		}

		// Login with new password
		loginRes, err := h.Login(ctx, &identityv1.LoginRequest{
			Identifier: storetest.Phone("reset_handler_user"),
			Password:   "newlyresetpassword999",
		})
		if err != nil {
			t.Fatalf("unexpected error logging in with new password: %v", err)
		}
		if loginRes.Result.GetPrincipal().GetId() == "" {
			t.Error("no user id")
		}
	})
}

func mintResetToken(t *testing.T, users *storetest.InMemoryUserRepository, userID string) string {
	t.Helper()
	raw := uuid.NewString()
	sum := sha256.Sum256([]byte(raw))
	now := time.Now()
	if err := users.CreateResetToken(context.Background(), store.PasswordResetToken{
		TokenHash: hex.EncodeToString(sum[:]), UserID: userID, ExpiresAt: now.Add(15 * time.Minute), CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestChangePasswordRevokesOtherSessionsKeepsCaller(t *testing.T) {
	users := storetest.NewInMemoryUserRepository()
	sess := storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	h := rpc.NewAuthHandler(newSvc(t, users, sess))
	ctx := context.Background()
	reg, err := h.Register(ctx, &identityv1.RegisterRequest{Phone: storetest.Phone("multi"), Password: "password123", Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	uid := reg.GetResult().GetPrincipal().GetId()
	b, err := h.Login(ctx, &identityv1.LoginRequest{Identifier: storetest.Phone("multi"), Password: "password123"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := h.Login(ctx, &identityv1.LoginRequest{Identifier: storetest.Phone("multi"), Password: "password123"})
	if err != nil {
		t.Fatal(err)
	}
	callerSID := parseSID(t, reg.GetResult().GetToken())
	if _, err := h.ChangePassword(metadata.NewIncomingContext(withPrincipal(ctx, userPrincipal(uid)), metadata.Pairs("x-principal-sid", callerSID)), &identityv1.ChangePasswordRequest{OldPassword: "password123", NewPassword: "password456"}); err != nil {
		t.Fatalf("change: %v", err)
	}
	for _, other := range []*identityv1.AuthResult{b.GetResult(), c.GetResult()} {
		_, err := h.RefreshSession(ctx, &identityv1.RefreshSessionRequest{RefreshToken: other.GetRefreshToken()})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("refresh of a revoked session = %v, want Unauthenticated", err)
		}
	}
	if _, err := h.RefreshSession(ctx, &identityv1.RefreshSessionRequest{RefreshToken: reg.GetResult().GetRefreshToken()}); err != nil {
		t.Fatalf("caller session must keep refreshing: %v", err)
	}
	n := 0
	for _, r := range sess.OutboxRows() {
		if r.EventType == "platform.identity.v1.SessionRevoked" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("SessionRevoked rows = %d, want 2", n)
	}
}
