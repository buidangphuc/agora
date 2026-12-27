package rpc_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/staff"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type staffAudit struct {
	mu     sync.Mutex
	down   bool
	events []auditx.Event
}

func (a *staffAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.down {
		return errors.New("audit down")
	}
	a.events = append(a.events, ev)
	return nil
}

func (a *staffAudit) recorded() []auditx.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.events)
}

func (a *staffAudit) setDown(down bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.down = down
}

type staffRPC struct {
	c     identityv1.StaffServiceClient
	pool  *pgxpool.Pool
	users *store.PostgresUserRepository
	svc   *identity.AuthService
	audit *staffAudit
}

func newStaffRPC(t *testing.T) staffRPC {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	users := store.NewPostgresUserRepository(pool)
	svc := newSvc(t, users, store.NewPostgresSessionRepository(pool))
	audit := &staffAudit{}
	logger := discardLogger()
	conn := startWire(t, rpc.Handlers{
		Staff: rpc.NewStaffHandler(staff.NewService(users, auditx.NewGate(audit, logger), svc), logger),
	}, logger)
	e := staffRPC{c: identityv1.NewStaffServiceClient(conn), pool: pool, users: users, svc: svc, audit: audit}
	e.account(t, "admin-1", "staff", "admin")
	return e
}

func ownerCtx() (context.Context, context.CancelFunc) { return mdCtx("admin,staff.manage") }

func (e staffRPC) group(t *testing.T, name string, permissions ...string) *identityv1.StaffGroup {
	t.Helper()
	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: name, Permissions: permissions})
	if err != nil {
		t.Fatalf("CreateStaffGroup: %v", err)
	}
	return resp.GetGroup()
}

func (e staffRPC) member(t *testing.T, identifier string, groups ...string) *identityv1.CreateStaffResponse {
	t.Helper()
	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: identifier, DisplayName: "Nguyen Van An", GroupIds: groups})
	if err != nil {
		t.Fatalf("CreateStaff: %v", err)
	}
	return resp
}

func (e staffRPC) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func wantStatus(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if status.Code(err) != want {
		t.Errorf("code = %v (%v), want %v", status.Code(err), err, want)
	}
}

func TestTheOwnerCreatesAGroup(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "Đội voucher", "voucher.view", "voucher.edit")

	ctx, cancel := ownerCtx()
	defer cancel()
	list, err := e.c.ListStaffGroups(ctx, &identityv1.ListStaffGroupsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.GetGroups()) != 1 || list.GetGroups()[0].GetId() != g.GetId() || list.GetGroups()[0].GetMemberCount() != 0 ||
		!slices.Equal(list.GetGroups()[0].GetPermissions(), []string{"voucher.edit", "voucher.view"}) {
		t.Fatalf("groups = %v", list.GetGroups())
	}
	ev := e.audit.recorded()
	if len(ev) != 1 || ev[0].Action != auditx.ActionStaffGroupCreate || ev[0].TargetType != auditx.TargetStaffGroup || ev[0].TargetID != g.GetId() ||
		ev[0].ActorID != "admin-1" || ev[0].Metadata["permissions"] != "voucher.edit,voucher.view" {
		t.Errorf("audit = %+v", ev)
	}
}

func TestAGroupRefusesPermissionsThatAreNotGrantable(t *testing.T) {
	e := newStaffRPC(t)
	for _, permissions := range [][]string{{"staff.manage"}, {"audit.write"}, {"admin"}, {"voucher.fly"}, {"voucher.edit"}, nil} {
		ctx, cancel := ownerCtx()
		_, err := e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "g", Permissions: permissions})
		cancel()
		wantCode(t, err, codes.InvalidArgument)
	}
	if n := e.count(t, "staff_groups"); n != 0 || len(e.audit.recorded()) != 0 {
		t.Errorf("groups = %d audit = %d, want none", n, len(e.audit.recorded()))
	}
}

func TestTheOwnerCreatesAStaffAccount(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "Đội voucher", "voucher.view")
	resp := e.member(t, storetest.Phone("staff.one"), g.GetId())

	m := resp.GetMember()
	if !otpShape.MatchString(resp.GetOneTimePassword()) || m.GetDisplayName() != "Nguyen Van An" || !strings.HasPrefix(m.GetLoginHint(), "••") ||
		len(m.GetGroups()) != 1 || m.GetGroups()[0].GetName() != "Đội voucher" || m.GetStatus() != identityv1.UserStatus_USER_STATUS_ACTIVE || m.GetLastLoginAt() != nil {
		t.Fatalf("member = %v", m)
	}
	u, err := e.users.GetByID(context.Background(), m.GetUserId())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.Roles, []string{"staff"}) || !u.MustChangePassword {
		t.Errorf("user roles = %v mustChange = %v", u.Roles, u.MustChangePassword)
	}
	if e.count(t, "consents") != 0 || e.count(t, "identity_outbox_events") != 0 {
		t.Error("a staff account wrote consents or events")
	}
	ev := e.audit.recorded()
	last := ev[len(ev)-1]
	if last.Action != auditx.ActionStaffCreate || last.TargetType != auditx.TargetUser || last.TargetID != m.GetUserId() ||
		last.Metadata["role"] != "staff" || last.Metadata["group_ids"] != g.GetId() {
		t.Errorf("audit = %+v", last)
	}
	ctx, cancel := ownerCtx()
	defer cancel()
	list, err := e.c.ListStaff(ctx, &identityv1.ListStaffRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.GetMembers()) != 2 || list.GetMembers()[0].GetUserId() != m.GetUserId() || len(list.GetMembers()[0].GetGroups()) != 1 {
		t.Errorf("members = %v", list.GetMembers())
	}
}

func TestAStaffAccountNeedsAFreeIdentifier(t *testing.T) {
	e := newStaffRPC(t)
	buyer, err := e.users.Create(context.Background(), store.User{ID: "buyer-1", Phone: storetest.Phone("taken"), PasswordHash: "x", Roles: []string{"buyer"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err = e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: buyer.Phone, DisplayName: "An"})
	wantCode(t, err, codes.AlreadyExists)
	for _, bad := range []*identityv1.CreateStaffRequest{
		{Identifier: "nope", DisplayName: "An"},
		{Identifier: storetest.Phone("free"), DisplayName: "  "},
		{Identifier: storetest.Phone("free"), DisplayName: strings.Repeat("a", 101)},
		{Identifier: storetest.Phone("free"), DisplayName: "An", GroupIds: []string{"unknown"}},
	} {
		_, err = e.c.CreateStaff(ctx, bad)
		wantCode(t, err, codes.InvalidArgument)
	}
	after, err := e.users.GetByID(context.Background(), buyer.ID)
	if err != nil || !slices.Equal(after.Roles, []string{"buyer"}) || e.count(t, "users") != 2 || len(e.audit.recorded()) != 0 {
		t.Errorf("after = %+v, %v", after, err)
	}
}

func TestGroupsAreOnlyForStaffAccounts(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "g", "voucher.view")
	for id, role := range map[string]string{"buyer-1": "buyer", "owner-1": "admin"} {
		if _, err := e.users.Create(context.Background(), store.User{ID: id, Phone: storetest.Phone(id), PasswordHash: "x", Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := ownerCtx()
	defer cancel()
	for _, id := range []string{"buyer-1", "owner-1", "nobody"} {
		_, err := e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: id, GroupIds: []string{g.GetId()}})
		wantCode(t, err, codes.NotFound)
	}
	m := e.member(t, storetest.Phone("member")).GetMember()
	_, err := e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: m.GetUserId(), GroupIds: []string{"unknown"}})
	wantCode(t, err, codes.InvalidArgument)
	many := make([]string, 21)
	for i := range many {
		many[i] = strings.Repeat("x", i+1)
	}
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: m.GetUserId(), GroupIds: many})
	wantCode(t, err, codes.InvalidArgument)
	if n := e.count(t, "staff_group_members"); n != 0 {
		t.Errorf("memberships = %d, want 0", n)
	}
}

func staffCalls(ctx context.Context, c identityv1.StaffServiceClient) map[string]error {
	_, a := c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: storetest.Phone("x"), DisplayName: "x"})
	_, b := c.ListStaff(ctx, &identityv1.ListStaffRequest{})
	_, d := c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: "x"})
	_, e := c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "x", Permissions: []string{"voucher.view"}})
	_, f := c.ListStaffGroups(ctx, &identityv1.ListStaffGroupsRequest{})
	return map[string]error{"CreateStaff": a, "ListStaff": b, "SetStaffGroups": d, "CreateStaffGroup": e, "ListStaffGroups": f}
}

func TestStaffServiceIsForTheOwnerOnly(t *testing.T) {
	e := newStaffRPC(t)
	visitor, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, err := range staffCalls(visitor, e.c) {
		wantCode(t, err, codes.Unauthenticated)
	}
	for _, scopes := range []string{"listing.read,order.write", "listing.write", "eval.label", "voucher.view,voucher.edit", "admin,order.admin,promotion.admin"} {
		ctx, done := mdCtx(scopes)
		for _, err := range staffCalls(ctx, e.c) {
			wantCode(t, err, codes.PermissionDenied)
		}
		done()
	}
	if e.count(t, "users") != 1 || e.count(t, "staff_groups") != 0 || len(e.audit.recorded()) != 0 {
		t.Error("a refused call left a trace")
	}
}

func TestAStaffChangeWithoutAuditIsRefused(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "g", "voucher.view")
	other := e.group(t, "other", "campaign.view")
	m := e.member(t, storetest.Phone("member"), g.GetId()).GetMember()
	e.audit.setDown(true)

	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: storetest.Phone("second"), DisplayName: "B", GroupIds: []string{g.GetId()}})
	wantCode(t, err, codes.Unavailable)
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: m.GetUserId(), GroupIds: []string{other.GetId()}})
	wantCode(t, err, codes.Unavailable)
	_, err = e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "third", Permissions: []string{"voucher.view"}})
	wantCode(t, err, codes.Unavailable)

	var kept string
	if err := e.pool.QueryRow(context.Background(), `SELECT group_id FROM staff_group_members`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if e.count(t, "users") != 2 || e.count(t, "staff_groups") != 2 || e.count(t, "staff_group_members") != 1 || kept != g.GetId() {
		t.Errorf("users = %d groups = %d members = %d", e.count(t, "users"), e.count(t, "staff_groups"), e.count(t, "staff_group_members"))
	}
}

func TestStaffAuditEntriesHoldNoContactData(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "g", "voucher.view")
	other := e.group(t, "other", "campaign.view")
	phone := storetest.Phone("private")
	resp := e.member(t, phone, g.GetId())
	ctx, cancel := ownerCtx()
	defer cancel()
	set, err := e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: resp.GetMember().GetUserId(), GroupIds: []string{other.GetId()}})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.GetMember().GetGroups()) != 1 || set.GetMember().GetGroups()[0].GetId() != other.GetId() || set.GetSessionsRevoked() != 0 {
		t.Errorf("set = %v", set)
	}
	events := e.audit.recorded()
	last := events[len(events)-1]
	if last.Action != auditx.ActionStaffSetGroups || last.Metadata["added"] != other.GetId() || last.Metadata["removed"] != g.GetId() {
		t.Errorf("audit = %+v", last)
	}
	for _, ev := range events {
		for k, v := range ev.Metadata {
			for _, secret := range []string{phone, strings.TrimPrefix(phone, "+84"), "Nguyen", resp.GetOneTimePassword()} {
				if strings.Contains(v, secret) {
					t.Errorf("%s metadata %s holds contact data or the password", ev.Action, k)
				}
			}
		}
	}
}
