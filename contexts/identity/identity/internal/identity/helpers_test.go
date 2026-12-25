package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

var testRefreshKey = []byte("test-refresh-token-hmac-secret-0001")

type nopAudit struct{}

func (nopAudit) WriteAuditEvent(context.Context, auditx.Event) error { return nil }

func newGate(w auditx.Writer) *auditx.Gate {
	return auditx.NewGate(w, slog.New(slog.DiscardHandler))
}

func newSvcAudit(t *testing.T, users store.UserRepository, sessions store.SessionRepository, w auditx.Writer) *identity.AuthService {
	t.Helper()
	svc, err := identity.NewAuthService(users, sessions, testSigner(t), time.Hour, testRefreshKey, newGate(w))
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	return svc
}

func newSvc(t *testing.T, users store.UserRepository, sessions store.SessionRepository) *identity.AuthService {
	t.Helper()
	return newSvcAudit(t, users, sessions, nopAudit{})
}

const resetTTL = 15 * time.Minute

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func mintResetToken(t *testing.T, users *storetest.InMemoryUserRepository, userID string, now time.Time) string {
	t.Helper()
	raw := uuid.NewString()
	if err := users.CreateResetToken(context.Background(), store.PasswordResetToken{TokenHash: sha256Hex(raw), UserID: userID, ExpiresAt: now.Add(resetTTL), CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	return raw
}

func insertResetToken(ctx context.Context, pool *pgxpool.Pool, userID string, now time.Time) (string, error) {
	raw := uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO password_reset_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, sha256Hex(raw), userID, now.Add(resetTTL))
	return raw, err
}
