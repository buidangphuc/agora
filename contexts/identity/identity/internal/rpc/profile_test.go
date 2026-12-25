package rpc_test

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func ctxWith(t commonv1.PrincipalType, scopes ...string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{
		Id: "p-1", Type: t, Scopes: scopes,
	})
}

func newProfileHandler(t *testing.T) *rpc.ProfileHandler {
	t.Helper()
	repo := storetest.NewInMemoryUserRepository()
	for _, u := range []store.User{
		{ID: "u1", DisplayName: "An", PasswordHash: "secret-hash"},
		{ID: "u2", DisplayName: "Bình", PasswordHash: "secret-hash"},
	} {
		if _, err := repo.Create(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	return rpc.NewProfileHandler(repo, nil)
}

func TestGetPublicProfiles_ServicePrincipal(t *testing.T) {
	h := newProfileHandler(t)
	ctx := ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, "identity.read")
	res, err := h.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{"u1", "u2", "u1", "missing", ""}})
	if err != nil {
		t.Fatalf("GetPublicProfiles: %v", err)
	}
	got := map[string]string{}
	for _, p := range res.GetProfiles() {
		got[p.GetUserId()] = p.GetDisplayName()
	}
	if len(got) != 2 || got["u1"] != "An" || got["u2"] != "Bình" {
		t.Fatalf("profiles = %v, want u1=An u2=Bình only", got)
	}
}

func TestGetPublicProfiles_NoLoginIsExposed(t *testing.T) {
	repo := storetest.NewInMemoryUserRepository()
	if _, err := repo.Create(context.Background(), store.User{ID: "u-nameless", Phone: "+84912345678", Email: "an@example.com", PendingEmail: "new@example.com"}); err != nil {
		t.Fatal(err)
	}
	ctx := ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, "identity.read")
	res, err := rpc.NewProfileHandler(repo, nil).GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{"u-nameless"}})
	if err != nil || len(res.GetProfiles()) != 1 {
		t.Fatalf("profiles = %v, %v, want one", res.GetProfiles(), err)
	}
	if name := res.GetProfiles()[0].GetDisplayName(); name != "" {
		t.Errorf("display name = %q, want empty", name)
	}
}

func TestGetPublicProfiles_UserPrincipalDenied(t *testing.T) {
	h := newProfileHandler(t)
	// A user token that claims the scope is still rejected: type must be identity.
	for _, ctx := range []context.Context{
		ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_USER, "identity.read", "admin"),
		ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_USER),
	} {
		_, err := h.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{"u1"}})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("user principal: code = %v, want PermissionDenied", status.Code(err))
		}
	}
}

func TestGetPublicProfiles_ServiceMissingScopeDenied(t *testing.T) {
	h := newProfileHandler(t)
	ctx := ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, "listing.read")
	_, err := h.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{"u1"}})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v, want PermissionDenied", status.Code(err))
	}
}

func TestGetPublicProfiles_NoPrincipalUnauthenticated(t *testing.T) {
	h := newProfileHandler(t)
	_, err := h.GetPublicProfiles(context.Background(), &identityv1.GetPublicProfilesRequest{UserIds: []string{"u1"}})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", status.Code(err))
	}
}

func TestGetPublicProfiles_MaxIDs(t *testing.T) {
	h := newProfileHandler(t)
	ctx := ctxWith(commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, "identity.read")
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = fmt.Sprintf("u-%d", i)
	}
	_, err := h.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: ids})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("101 ids: code = %v, want InvalidArgument", status.Code(err))
	}
	if _, err := h.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: ids[:100]}); err != nil {
		t.Fatalf("100 ids should pass: %v", err)
	}
}
