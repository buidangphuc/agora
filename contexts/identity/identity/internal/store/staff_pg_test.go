package store_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/token"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func noAudit(context.Context) error { return nil }

func noChangeAudit(context.Context, []string, []string) error { return nil }

func seedOwner(t testing.TB, repo *store.PostgresUserRepository) {
	t.Helper()
	_, err := repo.Create(context.Background(), store.User{ID: "owner", Phone: storetest.Phone("owner"), PasswordHash: "x", Roles: []string{"admin"}})
	if err != nil && !errors.Is(err, store.ErrConflict) {
		t.Fatalf("seed owner: %v", err)
	}
}

func staffGroup(t testing.TB, repo *store.PostgresUserRepository, name string, permissions ...string) store.StaffGroup {
	t.Helper()
	seedOwner(t, repo)
	g, err := repo.CreateStaffGroup(context.Background(), store.StaffGroup{
		ID: uuid.NewString(), Name: name, Permissions: permissions, CreatedBy: "owner", CreatedAt: time.Now(),
	}, noAudit)
	if err != nil {
		t.Fatalf("create group %s: %v", name, err)
	}
	return g
}

func staffMember(t testing.TB, repo *store.PostgresUserRepository, name string, groups ...string) store.User {
	t.Helper()
	seedOwner(t, repo)
	hash, err := bcrypt.GenerateFromPassword([]byte("staff-password-1"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	m, err := repo.CreateStaff(context.Background(), store.User{
		ID: uuid.NewString(), Phone: storetest.Phone(name), DisplayName: name, PasswordHash: string(hash), Roles: []string{"staff"},
	}, groups, "owner", time.Now(), noAudit)
	if err != nil {
		t.Fatalf("create staff %s: %v", name, err)
	}
	return m.User
}

func revokeRow(s store.Session) (store.OutboxRow, error) {
	return store.OutboxRow{EventID: uuid.NewString(), AggregateType: "User", AggregateID: s.UserID, EventType: evSessionRevoked, Payload: []byte(s.ID)}, nil
}

func openSession(t testing.TB, pool *pgxpool.Pool, userID string) store.Session {
	t.Helper()
	s, err := store.NewPostgresSessionRepository(pool).CreateSession(context.Background(), store.Session{UserID: userID})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return s
}

func countWhere(t testing.TB, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func groupIDsOf(t testing.TB, pool *pgxpool.Pool, userID string) []string {
	t.Helper()
	var ids []string
	if err := pool.QueryRow(context.Background(), `SELECT ARRAY(SELECT group_id FROM staff_group_members WHERE user_id = $1 ORDER BY group_id)`, userID).Scan(&ids); err != nil {
		t.Fatalf("read memberships: %v", err)
	}
	return ids
}

func TestGroupsAreListedWithPermissionsAndMembers(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	b := staffGroup(t, repo, "B team", "campaign.view")
	a := staffGroup(t, repo, "A team", "voucher.view", "voucher.edit")
	staffMember(t, repo, "one", a.ID)
	staffMember(t, repo, "two", a.ID)

	got, err := repo.ListStaffGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != a.ID || got[1].ID != b.ID {
		t.Fatalf("groups = %+v, want A team then B team", got)
	}
	if !slices.Equal(got[0].Permissions, []string{"voucher.edit", "voucher.view"}) || got[0].MemberCount != 2 || got[1].MemberCount != 0 {
		t.Errorf("groups = %+v", got)
	}

	members, next, err := repo.ListStaff(ctx, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || next == "" || members[0].User.DisplayName != "two" || len(members[0].Groups) != 1 || members[0].Groups[0].Name != "A team" || !members[0].LastLoginAt.IsZero() {
		t.Fatalf("first page = %+v next %q", members, next)
	}
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	for i, row := range []struct {
		at      time.Time
		success bool
	}{{at, true}, {at.Add(-time.Hour), true}, {at.Add(time.Minute), false}} {
		if _, err := pool.Exec(ctx, `INSERT INTO login_history (id, user_id, ip, success, created_at) VALUES ($1, $2, '', $3, $4)`,
			uuid.NewString(), members[0].User.ID, row.success, row.at); err != nil {
			t.Fatalf("history %d: %v", i, err)
		}
	}
	members, _, err = repo.ListStaff(ctx, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 3 || !members[0].LastLoginAt.Equal(at) {
		t.Errorf("last login = %v, want %v", members[0].LastLoginAt, at)
	}
}

func TestAGroupNameIsTakenIgnoringCase(t *testing.T) {
	repo := store.NewPostgresUserRepository(latestPool(t))
	staffGroup(t, repo, "Voucher Team", "voucher.view")
	audited := false
	_, err := repo.CreateStaffGroup(context.Background(), store.StaffGroup{ID: uuid.NewString(), Name: "voucher team", Permissions: []string{"voucher.view"}, CreatedBy: "owner", CreatedAt: time.Now()},
		func(context.Context) error { audited = true; return nil })
	if !errors.Is(err, store.ErrGroupNameTaken) || audited {
		t.Fatalf("err = %v audited = %v, want ErrGroupNameTaken without audit", err, audited)
	}
}

func TestStaffAreNotCountedAsCustomers(t *testing.T) {
	repo := store.NewPostgresUserRepository(latestPool(t))
	staffMember(t, repo, "worker")
	got, err := repo.AccountStats(context.Background(), time.Now().Add(-24*time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	if n := got.Weeks[0].New + got.Weeks[1].New + got.Accepted + got.Refused + got.NoAnswer; n != 0 {
		t.Errorf("stats = %+v, want nothing counted", got)
	}
}

func TestTakingAGroupAwayRevokesEverySession(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	a := staffGroup(t, repo, "a", "voucher.view")
	b := staffGroup(t, repo, "b", "campaign.view")
	u := staffMember(t, repo, "member", a.ID, b.ID)
	openSession(t, pool, u.ID)
	openSession(t, pool, u.ID)

	var added, removed []string
	m, revoked, err := repo.SetStaffGroups(ctx, u.ID, []string{b.ID}, "owner", time.Now(), revokeRow,
		func(_ context.Context, ad, rm []string) error { added, removed = ad, rm; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 2 || len(added) != 0 || !slices.Equal(removed, []string{a.ID}) || len(m.Groups) != 1 {
		t.Fatalf("revoked = %d added = %v removed = %v member = %+v", revoked, added, removed, m)
	}
	if got := countWhere(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, u.ID); got != 0 {
		t.Errorf("live sessions = %d", got)
	}
	if got := countWhere(t, pool, `SELECT count(*) FROM `+outboxTable+` WHERE event_type = $1`, evSessionRevoked); got != 2 {
		t.Errorf("events = %d, want 2", got)
	}
	permissions, err := repo.StaffPermissions(ctx, u.ID)
	if err != nil || !slices.Equal(permissions, []string{"campaign.view"}) {
		t.Errorf("permissions = %v, %v", permissions, err)
	}
}

func TestAddingAGroupRevokesNothing(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	a := staffGroup(t, repo, "a", "voucher.view")
	b := staffGroup(t, repo, "b", "campaign.view")
	u := staffMember(t, repo, "member", a.ID)
	openSession(t, pool, u.ID)

	_, revoked, err := repo.SetStaffGroups(context.Background(), u.ID, []string{a.ID, b.ID}, "owner", time.Now(), revokeRow, noChangeAudit)
	if err != nil {
		t.Fatal(err)
	}
	if live := countWhere(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, u.ID); revoked != 0 || live != 1 {
		t.Errorf("revoked = %d live = %d", revoked, live)
	}
}

func TestTwoChangesOfOneMemberDoNotMix(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	var ids []string
	for _, name := range []string{"a", "b", "c", "d"} {
		ids = append(ids, staffGroup(t, repo, name, "voucher.view").ID)
	}
	first, second := []string{ids[0], ids[1]}, []string{ids[2], ids[3]}
	slices.Sort(first)
	slices.Sort(second)
	u := staffMember(t, repo, "member")
	for range 25 {
		var wg sync.WaitGroup
		for _, set := range [][]string{first, second} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, _, err := repo.SetStaffGroups(context.Background(), u.ID, set, "owner", time.Now(), revokeRow, noChangeAudit); err != nil {
					t.Errorf("set groups: %v", err)
				}
			}()
		}
		wg.Wait()
		if got := groupIDsOf(t, pool, u.ID); !slices.Equal(got, first) && !slices.Equal(got, second) {
			t.Fatalf("groups = %v, want %v or %v", got, first, second)
		}
	}
}

func scopesOfToken(t testing.TB, raw string) []string {
	t.Helper()
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Sid    string   `json:"sid"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(body, &claims); err != nil {
		t.Fatal(err)
	}
	return append([]string{claims.Sid}, claims.Scopes...)
}

type silentAudit struct{}

func (silentAudit) WriteAuditEvent(context.Context, auditx.Event) error { return nil }

func TestARemovalDuringSignInsLeavesNoLiveSessionWithTheRight(t *testing.T) {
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
	g := staffGroup(t, repo, "vouchers", "voucher.view")

	for round := range 5 {
		u := staffMember(t, repo, "member-"+uuid.NewString(), g.ID)
		var (
			wg       sync.WaitGroup
			done     atomic.Bool
			signedIn atomic.Int32
			mu       sync.Mutex
			tokens   []string
		)
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for after := 0; after < 2; {
					if done.Load() {
						after++
					}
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
		if _, _, err := repo.SetStaffGroups(context.Background(), u.ID, nil, "owner", time.Now(), revokeRow, noChangeAudit); err != nil {
			t.Errorf("remove: %v", err)
		}
		done.Store(true)
		wg.Wait()

		withRight := 0
		for _, raw := range tokens {
			claims := scopesOfToken(t, raw)
			if !slices.Contains(claims[1:], "voucher.view") {
				continue
			}
			withRight++
			if countWhere(t, pool, `SELECT count(*) FROM sessions WHERE id = $1 AND NOT revoked`, claims[0]) != 0 {
				t.Fatalf("round %d: session %s is live and carries voucher.view", round, claims[0])
			}
		}
		if withRight == 0 {
			t.Fatalf("round %d: no sign-in happened before the removal", round)
		}
	}
}

func TestTheErasureDeletesMemberships(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	g := staffGroup(t, repo, "g", "voucher.view")
	u := staffMember(t, repo, "leaver", g.ID)
	now := time.Now()
	if _, err := pool.Exec(context.Background(), `UPDATE users SET deletion_requested_at = $2, erase_after = $2 WHERE id = $1`, u.ID, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	erased, err := repo.EraseOne(context.Background(), u.ID, now, revokeRow, userErasedEnqueue(""))
	if err != nil || !erased {
		t.Fatalf("erase = %v, %v", erased, err)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM staff_group_members WHERE user_id = $1`, u.ID); n != 0 {
		t.Errorf("memberships = %d, want 0", n)
	}
}
