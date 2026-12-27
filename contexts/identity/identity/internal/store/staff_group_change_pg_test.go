package store_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/token"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func noGroupAudit(context.Context, []string, []string, int) error { return nil }

func liveSessions(t testing.TB, pool *pgxpool.Pool, userID string) int {
	t.Helper()
	return countWhere(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, userID)
}

func TestTakingAPermissionAwayRevokesTheMembers(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	g := staffGroup(t, repo, "vouchers", "voucher.view", "voucher.edit")
	other := staffGroup(t, repo, "campaigns", "campaign.view")
	var members []store.User
	for _, name := range []string{"one", "two", "three"} {
		u := staffMember(t, repo, name, g.ID)
		openSession(t, pool, u.ID)
		members = append(members, u)
	}
	outsider := staffMember(t, repo, "four", other.ID)
	openSession(t, pool, outsider.ID)

	var added, removed []string
	count := -1
	got, revoked, err := repo.UpdateStaffGroup(ctx, store.StaffGroup{ID: g.ID, Name: "vouchers", Permissions: []string{"voucher.view"}}, revokeRow,
		func(_ context.Context, ad, rm []string, n int) error { added, removed, count = ad, rm, n; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 3 || count != 3 || len(added) != 0 || !slices.Equal(removed, []string{"voucher.edit"}) || got.MemberCount != 3 || !slices.Equal(got.Permissions, []string{"voucher.view"}) {
		t.Fatalf("revoked = %d count = %d added = %v removed = %v group = %+v", revoked, count, added, removed, got)
	}
	for _, u := range members {
		if n := liveSessions(t, pool, u.ID); n != 0 {
			t.Errorf("member %s has %d live sessions", u.DisplayName, n)
		}
		permissions, err := repo.StaffPermissions(ctx, u.ID)
		if err != nil || !slices.Equal(permissions, []string{"voucher.view"}) {
			t.Errorf("permissions of %s = %v, %v", u.DisplayName, permissions, err)
		}
	}
	if n := liveSessions(t, pool, outsider.ID); n != 1 {
		t.Errorf("outsider live sessions = %d, want 1", n)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM `+outboxTable+` WHERE event_type = $1`, evSessionRevoked); n != 3 {
		t.Errorf("events = %d, want 3", n)
	}
}

func TestAddingAPermissionRevokesNothing(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	g := staffGroup(t, repo, "vouchers", "voucher.view")
	u := staffMember(t, repo, "member", g.ID)
	openSession(t, pool, u.ID)

	got, revoked, err := repo.UpdateStaffGroup(ctx, store.StaffGroup{ID: g.ID, Name: "renamed", Description: "d", Permissions: []string{"voucher.edit", "voucher.view"}}, revokeRow, noGroupAudit)
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 0 || liveSessions(t, pool, u.ID) != 1 || got.Name != "renamed" || got.Description != "d" {
		t.Errorf("revoked = %d group = %+v", revoked, got)
	}
	permissions, err := repo.StaffPermissions(ctx, u.ID)
	if err != nil || !slices.Equal(permissions, []string{"voucher.edit", "voucher.view"}) {
		t.Errorf("permissions = %v, %v", permissions, err)
	}
}

func TestAnArchivedGroupFreesItsNameAndItsMembers(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	g := staffGroup(t, repo, "vouchers", "voucher.view", "voucher.edit")
	var members []store.User
	for _, name := range []string{"one", "two"} {
		u := staffMember(t, repo, name, g.ID)
		openSession(t, pool, u.ID)
		members = append(members, u)
	}

	var removed []string
	count := -1
	revoked, err := repo.ArchiveStaffGroup(ctx, g.ID, time.Now(), revokeRow,
		func(_ context.Context, _, rm []string, n int) error { removed, count = rm, n; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 2 || count != 2 || !slices.Equal(removed, []string{"voucher.edit", "voucher.view"}) {
		t.Fatalf("revoked = %d count = %d removed = %v", revoked, count, removed)
	}
	for _, u := range members {
		permissions, err := repo.StaffPermissions(ctx, u.ID)
		if err != nil || len(permissions) != 0 || liveSessions(t, pool, u.ID) != 0 || len(groupIDsOf(t, pool, u.ID)) != 0 {
			t.Errorf("%s keeps %v, %v", u.DisplayName, permissions, err)
		}
	}
	staffGroup(t, repo, "vouchers", "voucher.view")
	if _, err := repo.ArchiveStaffGroup(ctx, g.ID, time.Now(), revokeRow, noGroupAudit); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second archive = %v, want ErrNotFound", err)
	}
}

func TestAChangeAndNewMembersDoNotMix(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := token.NewSigner(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "test-kid")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := identity.NewAuthService(repo, store.NewPostgresSessionRepository(pool), signer, time.Hour,
		[]byte("test-refresh-token-hmac-secret-0001"), auditx.NewGate(silentAudit{}, slog.New(slog.DiscardHandler)))
	if err != nil {
		t.Fatal(err)
	}
	g := staffGroup(t, repo, "vouchers", "voucher.view", "voucher.edit")
	var users []store.User
	for range 20 {
		users = append(users, staffMember(t, repo, "member-"+uuid.NewString()))
	}

	var (
		wg       sync.WaitGroup
		signedIn atomic.Int32
		mu       sync.Mutex
		tokens   []string
	)
	for _, u := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := repo.SetStaffGroups(context.Background(), u.ID, []string{g.ID}, "owner", time.Now(), revokeRow, noChangeAudit); err != nil {
				t.Errorf("add: %v", err)
				return
			}
			for range 3 {
				res, err := svc.Login(context.Background(), u.Phone, "staff-password-1")
				if err != nil {
					t.Errorf("login: %v", err)
					return
				}
				signedIn.Add(1)
				mu.Lock()
				tokens = append(tokens, res.Token)
				mu.Unlock()
			}
		}()
	}
	for signedIn.Load() < 10 && !t.Failed() {
		time.Sleep(time.Millisecond)
	}
	if _, _, err := repo.UpdateStaffGroup(context.Background(), store.StaffGroup{ID: g.ID, Name: "vouchers", Permissions: []string{"voucher.view"}}, revokeRow, noGroupAudit); err != nil {
		t.Errorf("update: %v", err)
	}
	wg.Wait()

	withRight := 0
	for _, raw := range tokens {
		claims := scopesOfToken(t, raw)
		if !slices.Contains(claims[1:], "voucher.edit") {
			continue
		}
		withRight++
		if countWhere(t, pool, `SELECT count(*) FROM sessions WHERE id = $1 AND NOT revoked`, claims[0]) != 0 {
			t.Fatalf("session %s is live and carries voucher.edit", claims[0])
		}
	}
	if withRight == 0 {
		t.Fatal("no sign-in happened before the change")
	}
}
