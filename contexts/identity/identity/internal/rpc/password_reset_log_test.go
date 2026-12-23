package rpc_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestRequestPasswordReset_LogsIssuanceWithFingerprintNotToken(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	svc := newMemSvc(t)
	h := rpc.NewAuthHandler(svc).WithLogger(logger).WithExposeResetToken(true)
	ctx := context.Background()
	reg, err := h.Register(ctx, &identityv1.RegisterRequest{Username: "audit_user", Password: "password123", Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.RequestPasswordReset(ctx, &identityv1.RequestPasswordResetRequest{Username: "audit_user"})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	uid := reg.GetResult().GetPrincipal().GetId()
	if strings.Contains(out, uid) {
		t.Errorf("raw user id leaked into log:\n%s", out)
	}
	for _, want := range []string{"password_reset.issued", "expires_at=", "token_fingerprint=" + identity.TokenFingerprint(res.ResetToken)} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, res.ResetToken) {
		t.Errorf("raw reset token leaked into log:\n%s", out)
	}
}

func TestPasswordResetLogsCarryNoPersonalData(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h := rpc.NewAuthHandler(newMemSvc(t)).WithLogger(logger).WithExposeResetToken(true)
	if _, err := h.RequestPasswordReset(context.Background(), &identityv1.RequestPasswordResetRequest{Username: "nobody-by-that-name"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "nobody-by-that-name") || strings.Contains(buf.String(), "password_reset.issued") {
		t.Errorf("unknown-username path logged identifying data: %s", buf.String())
	}
}
