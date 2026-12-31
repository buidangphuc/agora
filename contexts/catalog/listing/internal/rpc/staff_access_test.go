package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func member(permissions ...string) context.Context {
	return typedCtx("m-1", "user", append([]string{"listing.read"}, permissions...)...)
}

func TestEachModerationCallNeedsItsPermission(t *testing.T) {
	calls := []struct {
		name, permission string
		call             func(f *mhFixture, ctx context.Context) error
	}{
		{"ModerateListing", staffperm.ModerationDecide, func(f *mhFixture, ctx context.Context) error {
			_, err := f.h.ModerateListing(ctx, modReq("L-1", decApprove, 0, ""))
			return err
		}},
		{"ListModerationQueue", staffperm.ModerationView, func(f *mhFixture, ctx context.Context) error {
			_, err := f.h.ListModerationQueue(ctx, &listingv1.ListModerationQueueRequest{})
			return err
		}},
	}
	refused := map[string]context.Context{
		"visitor":          typedCtx("anonymous", "anonymous", "listing.read"),
		"seller":           typedCtx("seller-a", "user", "listing.read", "listing.write"),
		"admin scope only": typedCtx("admin-1", "user", "listing.read", "listing.write", "admin"),
		"service":          typedCtx("service-x", "service", "listing.read", staffperm.ModerationView, staffperm.ModerationDecide),
	}
	for _, c := range calls {
		f := newMHFixture()
		for who, ctx := range refused {
			want := codes.PermissionDenied
			if who == "visitor" {
				want = codes.Unauthenticated
			}
			if err := c.call(f, ctx); status.Code(err) != want {
				t.Errorf("%s by %s = %v, want %v", c.name, who, err, want)
			}
		}
		for _, held := range []string{staffperm.ModerationView, staffperm.ModerationDecide, staffperm.ReportView} {
			if held == c.permission {
				continue
			}
			if err := c.call(f, member(held)); status.Code(err) != codes.PermissionDenied {
				t.Errorf("%s by a member with %s = %v, want permission denied", c.name, held, err)
			}
		}
		if len(f.audit.calls) != 0 || len(f.txw.Rows()) != 0 {
			t.Errorf("%s: audit=%d events=%d after refusals", c.name, len(f.audit.calls), len(f.txw.Rows()))
		}
		if err := c.call(f, member(c.permission)); err != nil {
			t.Errorf("%s by a member with %s: %v", c.name, c.permission, err)
		}
	}
}

func TestOnlyModeratorsReadAListingThatIsNotOnSale(t *testing.T) {
	ids := []string{"l-draft", "l-held", "l-banned"}
	statuses := []string{"draft", "held", "banned"}
	f := newModFixture(modListing(ids[0], statuses[0]), modListing(ids[1], statuses[1]), modListing(ids[2], statuses[2]))
	batch := &listingv1.BatchGetListingsRequest{Ids: ids}
	for name, ctx := range map[string]context.Context{
		"stranger":         typedCtx("seller-b", "user", "listing.read", "listing.write"),
		"admin scope only": typedCtx("admin-1", "user", "listing.read", "admin"),
		"report.view":      member(staffperm.ReportView),
	} {
		for _, id := range ids {
			if _, err := f.h.GetListing(ctx, &listingv1.GetListingRequest{Id: id}); status.Code(err) != codes.NotFound {
				t.Errorf("%s GetListing %s = %v, want not found", name, id, err)
			}
		}
		if res, err := f.h.BatchGetListings(ctx, batch); err != nil || len(res.GetListings()) != 0 {
			t.Errorf("%s BatchGetListings = %v, %v, want nothing", name, batchIDs(res), err)
		}
		for _, st := range statuses {
			if _, err := f.h.ListListings(ctx, &listingv1.ListListingsRequest{StatusFilter: wireStatus(t, st)}); status.Code(err) != codes.PermissionDenied {
				t.Errorf("%s ListListings %s = %v, want permission denied", name, st, err)
			}
		}
	}
	for name, ctx := range map[string]context.Context{
		"moderator": member(staffperm.ModerationView),
		"service":   typedCtx("service-ai", "service", "listing.read"),
	} {
		for i, id := range ids {
			l := f.get(ctx, t, id)
			if len(l.GetModeration().GetFlags()) != 1 || l.GetModeration().GetNote() == "" {
				t.Errorf("%s GetListing %s moderation = %v, want note and flags", name, id, l.GetModeration())
			}
			res, err := f.h.ListListings(ctx, &listingv1.ListListingsRequest{StatusFilter: wireStatus(t, statuses[i])})
			if err != nil || len(res.GetListings()) != 1 {
				t.Errorf("%s ListListings %s = %v, %v, want one", name, statuses[i], res, err)
			}
		}
		if res, err := f.h.BatchGetListings(ctx, batch); err != nil || len(res.GetListings()) != len(ids) {
			t.Errorf("%s BatchGetListings = %v, %v, want all", name, batchIDs(res), err)
		}
	}
	owner := typedCtx("seller-a", "user", "listing.read", "listing.write")
	for _, id := range ids {
		m := f.get(owner, t, id).GetModeration()
		if m.GetNote() == "" || len(m.GetFlags()) != 0 {
			t.Errorf("owner %s moderation = %v, want the note without flags", id, m)
		}
	}
}

func TestStaffModerationIsAuditedFirst(t *testing.T) {
	seed := func() *mhFixture {
		return newMHFixture(
			mhListing("L-approve", "pending_review", modT1),
			mhListing("L-reject", "pending_review", modT1),
			mhListing("L-ban", "published", modT1),
		)
	}
	steps := []struct {
		id, decision, from string
		req                *listingv1.ModerateListingRequest
	}{
		{"L-approve", "approve", "pending_review", modReq("L-approve", decApprove, 0, "")},
		{"L-reject", "reject", "pending_review", modReq("L-reject", decReject, listingv1.ModerationReason_MODERATION_REASON_MISLEADING, "")},
		{"L-ban", "ban", "published", modReq("L-ban", decBan, listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT, "")},
	}
	ctx := member(staffperm.ModerationDecide)
	f := seed()
	for i, s := range steps {
		if _, err := f.h.ModerateListing(ctx, s.req); err != nil {
			t.Fatalf("%s: %v", s.decision, err)
		}
		if len(f.audit.calls) != i+1 {
			t.Fatalf("%s: audit entries = %d, want %d", s.decision, len(f.audit.calls), i+1)
		}
		got := f.audit.calls[i]
		if got.actor != "m-1" || got.listing != s.id || got.decision != s.decision || got.from != s.from {
			t.Errorf("%s: audit entry = %+v", s.decision, got)
		}
	}
	down := seed()
	down.audit.err = errors.New("audit down")
	for _, s := range steps {
		if _, err := down.h.ModerateListing(ctx, s.req); status.Code(err) != codes.Unavailable {
			t.Errorf("%s with audit down = %v, want unavailable", s.decision, err)
		}
		down.assertUnchanged(context.Background(), t, s.id, s.from)
	}
}

func wireStatus(t *testing.T, text string) listingv1.ListingStatus {
	t.Helper()
	st, ok := enumtext.Parse[listingv1.ListingStatus](text)
	if !ok {
		t.Fatalf("no listing status %q", text)
	}
	return st
}
