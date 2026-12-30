package rpc_test

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestTheLogNeedsAuditView(t *testing.T) {
	h, _ := newHandler(t)
	if _, err := h.WriteAuditEvent(asService("svc-order"), &auditv1.WriteAuditEventRequest{Action: "review.hide", TargetType: "review"}); err != nil {
		t.Fatalf("write: %v", err)
	}
	others := slices.DeleteFunc(staffperm.All(), func(p string) bool { return p == staffperm.AuditView })
	user := func(scopes ...string) context.Context {
		return principalCtx(auth.Principal{ID: "u-1", Type: auth.TypeUser, Scopes: scopes})
	}
	for _, c := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"visitor", context.Background(), codes.Unauthenticated},
		{"seller", user("listing.read", "listing.write"), codes.PermissionDenied},
		{"old scope", user("admin"), codes.PermissionDenied},
		{"every other permission", user(others...), codes.PermissionDenied},
		{"service with the name", principalCtx(auth.Principal{ID: "svc-1", Type: auth.TypeService, Scopes: []string{staffperm.AuditView}}), codes.PermissionDenied},
		{"audit member", user(staffperm.AuditView), codes.OK},
	} {
		res, err := h.QueryAuditLog(c.ctx, &auditv1.QueryAuditLogRequest{})
		if code(err) != c.want {
			t.Errorf("%s = %v, want %v", c.name, code(err), c.want)
		}
		if c.want == codes.OK && len(res.GetEvents()) != 1 {
			t.Errorf("%s got %d events, want 1", c.name, len(res.GetEvents()))
		}
	}
}
