package rpc_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func careMember(permissions ...string) context.Context {
	return principalCtx("care-1", auth.TypeUser, permissions...)
}

func TestEachDisputeStaffCallNeedsItsPermission(t *testing.T) {
	calls := []struct {
		name, permission string
		call             func(f *escFixture, id string, ctx context.Context) error
	}{
		{"ListDisputes", staffperm.DisputeView, func(f *escFixture, _ string, ctx context.Context) error {
			_, err := f.h.ListDisputes(ctx, &engagementv1.ListDisputesRequest{})
			return err
		}},
		{"ResolveDispute", staffperm.DisputeDecide, func(f *escFixture, id string, ctx context.Context) error {
			_, err := f.rule(ctx, id, stInvestigating, rulingNone)
			return err
		}},
	}
	refused := map[string]context.Context{
		"visitor":          anonCtx(),
		"buyer":            userCtx("buyer-1"),
		"admin scope only": principalCtx("admin-1", auth.TypeUser, append(append([]string{}, userScopes...), "admin")...),
		"service":          principalCtx("service-x", auth.TypeService, staffperm.DisputeView, staffperm.DisputeDecide),
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{})
			for who, ctx := range refused {
				want := codes.PermissionDenied
				if who == "visitor" {
					want = codes.Unauthenticated
				}
				if err := c.call(f, id, ctx); status.Code(err) != want {
					t.Errorf("%s by %s = %v, want %v", c.name, who, err, want)
				}
			}
			for _, held := range []string{staffperm.DisputeView, staffperm.DisputeDecide} {
				if held != c.permission {
					if err := c.call(f, id, careMember(held)); status.Code(err) != codes.PermissionDenied {
						t.Errorf("%s by a member with %s = %v, want permission denied", c.name, held, err)
					}
				}
			}
			f.assertNoAuditNoFact(t)
			if err := c.call(f, id, careMember(c.permission)); err != nil {
				t.Errorf("%s by a member with %s: %v", c.name, c.permission, err)
			}
		})
	}
}

func TestStaffDisputeDecisionsAreAuditedFirst(t *testing.T) {
	for _, c := range []struct {
		name   string
		from   store.DisputeStatus
		to     engagementv1.DisputeStatus
		ruling engagementv1.DisputeRuling
	}{
		{"investigate", store.DisputeStatusOpen, stInvestigating, rulingNone},
		{"resolve", store.DisputeStatusInvestigating, stResolved, rulingBuyer},
		{"reject", store.DisputeStatusOpen, stRejected, rulingNone},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{Status: c.from})
			f.audit.err = errors.New("audit down")
			if _, err := f.rule(careMember(staffperm.DisputeDecide), id, c.to, c.ruling); status.Code(err) != codes.Unavailable {
				t.Fatalf("with audit down = %v, want unavailable", err)
			}
			if d := f.stored(t, id); d.Status != c.from {
				t.Fatalf("changed without an audit entry: %+v", d)
			}
			f.audit.err = nil
			f.audit.generic = nil
			if _, err := f.rule(careMember(staffperm.DisputeDecide), id, c.to, c.ruling); err != nil {
				t.Fatalf("ResolveDispute: %v", err)
			}
			if len(f.audit.generic) != 1 || f.audit.generic[0].ActorID != "care-1" || f.audit.generic[0].TargetID != id {
				t.Fatalf("audit = %+v", f.audit.generic)
			}
		})
	}
}

func readBoth(ctx context.Context, f *escFixture, id string) (error, error) {
	_, getErr := f.h.GetDispute(ctx, &engagementv1.GetDisputeRequest{DisputeId: id})
	_, listErr := f.h.ListOrderDisputes(ctx, &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	return getErr, listErr
}

func TestStaffReadDisputesWithTheViewPermissionAlone(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{})
	f.orders.err = errors.New("order down")
	getErr, listErr := readBoth(careMember(staffperm.DisputeView), f, id)
	if getErr != nil || listErr != nil {
		t.Fatalf("GetDispute = %v, ListOrderDisputes = %v", getErr, listErr)
	}
	if f.orders.calls != 0 {
		t.Fatalf("order calls = %d, want 0", f.orders.calls)
	}
}

func TestOthersReadNoDisputeOfOthers(t *testing.T) {
	for who, ctx := range map[string]context.Context{
		"admin scope":         principalCtx("admin-1", auth.TypeUser, append(append([]string{}, userScopes...), "admin")...),
		"dispute.decide only": principalCtx("care-1", auth.TypeUser, append(append([]string{}, userScopes...), staffperm.DisputeDecide)...),
		"service":             principalCtx("service-x", auth.TypeService, append(append([]string{}, userScopes...), staffperm.DisputeView, "admin")...),
	} {
		t.Run(who, func(t *testing.T) {
			f := newEscFixture(t)
			id := f.seed(t, store.Dispute{})
			getErr, listErr := readBoth(ctx, f, id)
			if status.Code(getErr) != codes.NotFound || status.Code(listErr) != codes.PermissionDenied {
				t.Fatalf("GetDispute = %v, ListOrderDisputes = %v", getErr, listErr)
			}
		})
	}
}

func TestListDisputesOfOneUser(t *testing.T) {
	f := newEscFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return base.Add(time.Duration(h) * time.Hour) }
	second := f.seed(t, store.Dispute{ClaimantID: "u-2", DefendantID: "u-1", Status: store.DisputeStatusResolved, CreatedAt: at(2)})
	first := f.seed(t, store.Dispute{ClaimantID: "u-1", DefendantID: "u-3", Status: store.DisputeStatusOpen, CreatedAt: at(1)})
	other := f.seed(t, store.Dispute{ClaimantID: "u-2", DefendantID: "u-3", Status: store.DisputeStatusOpen, CreatedAt: at(3)})

	list := func(req *engagementv1.ListDisputesRequest) ([]string, string) {
		t.Helper()
		res, err := f.h.ListDisputes(careMember(staffperm.DisputeView), req)
		if err != nil {
			t.Fatalf("ListDisputes: %v", err)
		}
		var ids []string
		for _, d := range res.GetDisputes() {
			ids = append(ids, d.GetId())
		}
		return ids, res.GetPage().GetNextCursor()
	}
	if ids, _ := list(&engagementv1.ListDisputesRequest{UserId: "u-1"}); !slices.Equal(ids, []string{second, first}) {
		t.Errorf("of u-1 = %v, want %v", ids, []string{second, first})
	}
	if ids, _ := list(&engagementv1.ListDisputesRequest{UserId: "u-1", Status: stResolved}); !slices.Equal(ids, []string{second}) {
		t.Errorf("resolved of u-1 = %v, want %v", ids, []string{second})
	}
	if ids, _ := list(&engagementv1.ListDisputesRequest{}); !slices.Equal(ids, []string{first, second, other}) {
		t.Errorf("of everybody = %v", ids)
	}
	ids, cursor := list(&engagementv1.ListDisputesRequest{UserId: "u-1", Page: &commonv1.PageRequest{PageSize: 1}})
	rest, end := list(&engagementv1.ListDisputesRequest{UserId: "u-1", Page: &commonv1.PageRequest{PageSize: 1, Cursor: cursor}})
	if !slices.Equal(append(ids, rest...), []string{second, first}) || end != "" {
		t.Errorf("pages = %v then %v, cursor %q", ids, rest, end)
	}
}
