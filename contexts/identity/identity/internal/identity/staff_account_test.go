package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestAStaffAccountCannotSellOrHandOff(t *testing.T) {
	e := newStaffEnv(t)
	e.svc.WithSellerTerms([]string{"V1"}).WithHandoff(store.NewPostgresHandoffRepository(e.pool))
	u := e.account(t, "worker", "staff", false)
	sid, _ := tokenPayload(t, e.login(t, u).Token)["sid"].(string)
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: u.ID, Type: auth.TypeUser})

	if _, err := e.svc.BecomeSeller(ctx, sid, "V1"); !errors.Is(err, store.ErrRoleNotEligible) {
		t.Errorf("BecomeSeller err = %v, want ErrRoleNotEligible", err)
	}
	if _, err := e.svc.Mint(ctx, sid, identityv1.HandoffApp_HANDOFF_APP_SELLER); status.Code(err) != codes.PermissionDenied {
		t.Errorf("Mint err = %v, want PermissionDenied", err)
	}
	after, err := e.users.GetByID(context.Background(), u.ID)
	if err != nil || !slices.Equal(after.Roles, []string{"staff"}) {
		t.Errorf("roles = %v, %v", after.Roles, err)
	}
}

func TestRegisterDoesNotMakeStaff(t *testing.T) {
	e := newStaffEnv(t)
	res, err := e.svc.Register(context.Background(), storetest.Phone("visitor"), "password123", "staff")
	if err != nil {
		t.Fatal(err)
	}
	u, err := e.users.GetByID(context.Background(), res.UserID)
	if err != nil || !slices.Equal(u.Roles, []string{"buyer"}) {
		t.Errorf("roles = %v, %v", u.Roles, err)
	}
}
