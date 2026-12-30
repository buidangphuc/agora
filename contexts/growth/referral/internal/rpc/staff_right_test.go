package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestEachHeldRewardCallNeedsItsPermission(t *testing.T) {
	principal := func(typ auth.PrincipalType, scopes ...string) context.Context {
		return auth.WithPrincipal(context.Background(), auth.Principal{ID: "p-1", Type: typ, Scopes: scopes})
	}
	for _, c := range []struct {
		name          string
		ctx           context.Context
		list, resolve codes.Code
	}{
		{"visitor", context.Background(), codes.Unauthenticated, codes.Unauthenticated},
		{"buyer", userCtx("b0"), codes.PermissionDenied, codes.PermissionDenied},
		{"old scope", principal(auth.TypeUser, "admin"), codes.PermissionDenied, codes.PermissionDenied},
		{"service with both names", principal(auth.TypeService, staffperm.ReferralView, staffperm.ReferralDecide), codes.PermissionDenied, codes.PermissionDenied},
		{"view only", principal(auth.TypeUser, staffperm.ReferralView), codes.OK, codes.PermissionDenied},
		{"decide only", principal(auth.TypeUser, staffperm.ReferralDecide), codes.PermissionDenied, codes.OK},
	} {
		log := &auditLog{}
		h, _ := reviewHandler(t, log, 1)
		id := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards()[0].GetRewardId()
		if _, err := h.ListHeldRewards(c.ctx, &referralv1.ListHeldRewardsRequest{}); status.Code(err) != c.list {
			t.Errorf("%s: list = %v, want %v", c.name, status.Code(err), c.list)
		}
		if _, err := h.ResolveHeldReward(c.ctx, resolveReq(id, release, "ok")); status.Code(err) != c.resolve {
			t.Errorf("%s: resolve = %v, want %v", c.name, status.Code(err), c.resolve)
		}
		if c.resolve == codes.OK {
			continue
		}
		if held := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards(); len(held) != 1 || len(log.events) != 0 {
			t.Errorf("%s: %d rewards held with %d audit events, want it unchanged", c.name, len(held), len(log.events))
		}
	}
}
