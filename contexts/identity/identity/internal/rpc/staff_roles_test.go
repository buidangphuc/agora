package rpc_test

import (
	"slices"
	"testing"

	"google.golang.org/grpc/codes"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAnAccountThatShopsKeepsItsOwnerRole(t *testing.T) {
	e := newStaffRPC(t)
	ctx, cancel := ownerCtx()
	defer cancel()
	for name, c := range map[string]struct {
		roles []string
		owner bool
	}{
		"staff-seller": {[]string{"staff", "seller"}, true},
		"staff-buyer":  {[]string{"staff", "buyer"}, true},
		"admin-buyer":  {[]string{"admin", "buyer"}, false},
	} {
		id := e.account(t, name, c.roles...)
		_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: c.owner})
		wantCode(t, err, codes.FailedPrecondition)
		if u := e.user(t, id); !slices.Equal(u.Roles, c.roles) {
			t.Errorf("%s: roles = %v, want %v", name, u.Roles, c.roles)
		}
	}
}
