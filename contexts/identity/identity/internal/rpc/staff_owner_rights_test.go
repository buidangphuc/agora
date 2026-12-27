package rpc_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAnOwnerWhoSteppedDownCanChangeNothing(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "vouchers", "voucher.view")
	other := e.group(t, "campaigns", "campaign.view")
	member := e.member(t, storetest.Phone("member"), g.GetId()).GetMember().GetUserId()
	ended := e.member(t, storetest.Phone("ended")).GetMember().GetUserId()
	second := e.account(t, "owner-2", "staff", "admin")
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: ended}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	if _, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: "admin-1", Owner: false}); err != nil {
		t.Fatalf("step down: %v", err)
	}
	e.session(t, member)
	audited := len(e.audit.recorded())
	users := e.count(t, "users")
	before := []string{e.snapshot(t, "admin-1"), e.snapshot(t, second), e.snapshot(t, member), e.snapshot(t, ended)}

	calls := map[string]func() error{
		"CreateStaff": func() error {
			_, err := e.c.CreateStaff(ctx, &identityv1.CreateStaffRequest{Identifier: storetest.Phone("new"), DisplayName: "B"})
			return err
		},
		"SetStaffGroups": func() error {
			_, err := e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: member, GroupIds: []string{other.GetId()}})
			return err
		},
		"CreateStaffGroup": func() error {
			_, err := e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "third", Permissions: []string{"voucher.view"}})
			return err
		},
		"UpdateStaffGroup": func() error {
			_, err := e.c.UpdateStaffGroup(ctx, &identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "renamed", Permissions: []string{"campaign.view"}})
			return err
		},
		"ArchiveStaffGroup": func() error {
			_, err := e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: g.GetId()})
			return err
		},
		"EndStaff": func() error {
			_, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: member})
			return err
		},
		"RestoreStaff": func() error {
			_, err := e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: ended})
			return err
		},
		"ResetStaffPassword": func() error {
			_, err := e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: member})
			return err
		},
		"SetOwner": func() error {
			_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: "admin-1", Owner: true})
			return err
		},
	}
	for name, call := range calls {
		got := status.Convert(call())
		if got.Code() != codes.PermissionDenied || got.Message() != "only an active owner can do this" {
			t.Errorf("%s = %v %q", name, got.Code(), got.Message())
		}
	}

	if n := len(e.audit.recorded()); n != audited {
		t.Errorf("audited %d refused calls", n-audited)
	}
	if after := []string{e.snapshot(t, "admin-1"), e.snapshot(t, second), e.snapshot(t, member), e.snapshot(t, ended)}; !slices.Equal(after, before) {
		t.Errorf("accounts changed: %v", after)
	}
	groups := e.groups(t)
	if len(groups) != 2 || groups[1].GetName() != "vouchers" || groups[1].GetMemberCount() != 1 || !slices.Equal(groups[1].GetPermissions(), []string{"voucher.view"}) {
		t.Errorf("groups = %v", groups)
	}
	if e.count(t, "users") != users || e.liveSessions(t) != 1 || e.count(t, "staff_group_members") != 1 {
		t.Errorf("users = %d sessions = %d", e.count(t, "users"), e.liveSessions(t))
	}
}

func (e staffRPC) snapshot(t *testing.T, id string) string {
	t.Helper()
	var row string
	if err := e.pool.QueryRow(context.Background(), `SELECT users::text FROM users WHERE id = $1`, id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestTwoOwnersWhoRemoveEachOtherLeaveOne(t *testing.T) {
	e := newStaffRPC(t)
	second := e.account(t, "owner-2", "staff", "admin")
	for range 10 {
		if _, err := e.pool.Exec(context.Background(), `UPDATE users SET roles = ARRAY['staff', 'admin'] WHERE id IN ('admin-1', $1)`, second); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		results := make(chan codes.Code, 2)
		for actor, target := range map[string]string{"admin-1": second, second: "admin-1"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := mdCtxAs(actor, "user", "admin,staff.manage")
				defer cancel()
				_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: target, Owner: false})
				results <- status.Code(err)
			}()
		}
		wg.Wait()
		got := []codes.Code{<-results, <-results}
		slices.Sort(got)
		var owners int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE 'admin' = ANY(roles)`).Scan(&owners); err != nil {
			t.Fatal(err)
		}
		if owners != 1 || !slices.Equal(got, []codes.Code{codes.OK, codes.PermissionDenied}) {
			t.Fatalf("owners = %d, codes = %v", owners, got)
		}
	}
}

func TestAStaffStatusTimeFollowsTheOrderOfTheChanges(t *testing.T) {
	e := newStaffRPC(t)
	id := e.member(t, storetest.Phone("member")).GetMember().GetUserId()
	ahead := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET status_changed_at = $2 WHERE id = $1`, id, ahead); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: id}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	first := e.user(t, id).StatusChangedAt
	if _, err := e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: id}); err != nil {
		t.Fatalf("RestoreStaff: %v", err)
	}
	second := e.user(t, id).StatusChangedAt
	if !first.After(ahead) || !second.After(first) {
		t.Fatalf("times = %v then %v, stored before %v", first, second, ahead)
	}
	announced := e.announcedTimes(t)
	if len(announced) != 2 || !announced[0].Equal(first) || !announced[1].Equal(second) {
		t.Errorf("announced = %v, stored %v and %v", announced, first, second)
	}
}

func (e staffRPC) announcedTimes(t *testing.T) []time.Time {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT payload FROM identity_outbox_events WHERE event_type LIKE '%UserStatusChanged'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var envelope eventsv1.EventEnvelope
		var changed identityv1.UserStatusChanged
		if err := proto.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(envelope.GetPayload(), &changed); err != nil {
			t.Fatal(err)
		}
		out = append(out, changed.GetChangedAt().AsTime())
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}
