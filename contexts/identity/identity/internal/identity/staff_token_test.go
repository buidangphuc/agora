package identity_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const staffPassword = "staff-password-1"

type staffEnv struct {
	pool  *pgxpool.Pool
	users *store.PostgresUserRepository
	svc   *identity.AuthService
}

func newStaffEnv(t *testing.T) staffEnv {
	t.Helper()
	pool := identityPool(t)
	users := store.NewPostgresUserRepository(pool)
	return staffEnv{pool: pool, users: users, svc: newSvc(t, users, store.NewPostgresSessionRepository(pool))}
}

func (e staffEnv) account(t *testing.T, name, role string, mustChange bool) store.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(staffPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u, err := e.users.Create(context.Background(), store.User{
		ID: uuid.NewString(), Phone: storetest.Phone(name), DisplayName: name,
		PasswordHash: string(hash), Roles: []string{role}, MustChangePassword: mustChange,
	})
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	return u
}

func (e staffEnv) group(t *testing.T, member string, permissions ...string) {
	t.Helper()
	ctx, id := context.Background(), uuid.NewString()
	if _, err := e.pool.Exec(ctx, `INSERT INTO staff_groups (id, name, created_by, created_at) VALUES ($1, $1, 'owner', now())`, id); err != nil {
		t.Fatal(err)
	}
	for _, p := range permissions {
		if _, err := e.pool.Exec(ctx, `INSERT INTO staff_group_permissions (group_id, permission) VALUES ($1, $2)`, id, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO staff_group_members (group_id, user_id, added_by, added_at) VALUES ($1, $2, 'owner', now())`, id, member); err != nil {
		t.Fatal(err)
	}
}

func (e staffEnv) login(t *testing.T, u store.User) identity.AuthResult {
	t.Helper()
	res, err := e.svc.Login(context.Background(), u.Phone, staffPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return res
}

func (e staffEnv) refresh(t *testing.T, res identity.AuthResult) identity.AuthResult {
	t.Helper()
	out, err := e.svc.RefreshSession(context.Background(), res.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	return out
}

func wantScopes(t *testing.T, res identity.AuthResult, want ...string) {
	t.Helper()
	_, got := jwtClaims(t, res.Token)
	got = slices.Clone(got)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("scopes = %v, want %v", got, want)
	}
}

func lifeOf(t *testing.T, res identity.AuthResult) time.Duration {
	t.Helper()
	claims := tokenPayload(t, res.Token)
	exp, _ := claims["exp"].(float64)
	iat, _ := claims["iat"].(float64)
	return time.Duration(exp-iat) * time.Second
}

func TestAStaffTokenCarriesTheUnionOfItsGroups(t *testing.T) {
	e := newStaffEnv(t)
	u := e.account(t, "union", "staff", false)
	e.group(t, u.ID, staffperm.VoucherView, staffperm.VoucherEdit)
	e.group(t, u.ID, staffperm.CampaignView, staffperm.VoucherView)
	want := []string{"listing.read", "search:read", "shop.read", staffperm.VoucherView, staffperm.VoucherEdit, staffperm.CampaignView}

	signedIn := e.login(t, u)
	wantScopes(t, signedIn, want...)
	wantScopes(t, e.refresh(t, signedIn), want...)
}

func TestAStaffMemberWithoutAGroupReadsLikeAVisitor(t *testing.T) {
	e := newStaffEnv(t)
	wantScopes(t, e.login(t, e.account(t, "nogroup", "staff", false)), "listing.read", "search:read", "shop.read")
}

func TestAStaffMemberChangesTheOneTimePasswordFirst(t *testing.T) {
	e := newStaffEnv(t)
	u := e.account(t, "onetime", "staff", true)
	e.group(t, u.ID, staffperm.VoucherView)

	first := e.login(t, u)
	wantScopes(t, first)
	sid, _ := tokenPayload(t, first.Token)["sid"].(string)
	if err := e.svc.ChangePassword(context.Background(), u.ID, sid, staffPassword, "a-new-password-1"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	after, err := e.svc.Login(context.Background(), u.Phone, "a-new-password-1")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	wantScopes(t, after, "listing.read", "search:read", "shop.read", staffperm.VoucherView)
}

func TestTokensOfStaffAndOwnerLive15Minutes(t *testing.T) {
	e := newStaffEnv(t)
	for role, want := range map[string]time.Duration{"staff": 15 * time.Minute, "admin": 15 * time.Minute, "buyer": time.Hour} {
		signedIn := e.login(t, e.account(t, "life-"+role, role, false))
		for step, res := range map[string]identity.AuthResult{"sign-in": signedIn, "refresh": e.refresh(t, signedIn)} {
			if got := lifeOf(t, res); got != want {
				t.Errorf("%s %s life = %v, want %v", role, step, got, want)
			}
		}
	}
}
