package identity_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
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
