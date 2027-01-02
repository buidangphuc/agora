package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func (f *reviewFixture) unhide(ctx context.Context, id, reason string) error {
	_, err := f.h.UnhideReview(ctx, &engagementv1.UnhideReviewRequest{ReviewId: id, Reason: reason, ReasonCode: engagementv1.UnhideReviewReason_UNHIDE_REVIEW_REASON_OTHER})
	return err
}

func (f *reviewFixture) hidden(t *testing.T, listing string, rating int32) string {
	t.Helper()
	rev := f.seed(t, listing, "s-1", rating, true)
	if _, err := f.hide(adminCtxAs("adm-1"), rev.ID, "spam link"); err != nil {
		t.Fatal(err)
	}
	return rev.ID
}

func (f *reviewFixture) stillHidden(t *testing.T, id string) {
	t.Helper()
	if rev, err := f.repo.GetReview(t.Context(), id); err != nil || rev.HiddenAt == nil {
		t.Fatalf("review = %+v, %v; want it hidden", rev, err)
	}
}

func TestUnhideReviewRestoresTheListAndTheRatings(t *testing.T) {
	f := newReviewFixture(t)
	f.seed(t, "L-1", "s-1", 5, true)
	f.seed(t, "L-1", "s-1", 3, true)
	id := f.hidden(t, "L-1", 1)
	if n := f.count("L-1"); n != 2 {
		t.Fatalf("listed = %d after the hide, want 2", n)
	}
	if err := f.unhide(adminCtx(), id, "wrong hide"); err != nil {
		t.Fatal(err)
	}
	if n := f.count("L-1"); n != 3 {
		t.Fatalf("listed = %d, want 3", n)
	}
	listing, err := f.h.GetListingRatingSummary(t.Context(), &engagementv1.GetListingRatingSummaryRequest{ListingId: "L-1"})
	if err != nil || listing.GetAverageRating() != 3 || listing.GetReviewCount() != 3 {
		t.Fatalf("listing summary = %v, %v; want 3.0 of 3", listing, err)
	}
	shop, err := f.h.GetShopRatingSummary(t.Context(), &engagementv1.GetShopRatingSummaryRequest{SellerId: "s-1"})
	if err != nil || shop.GetAverageRating() != 3 || shop.GetReviewCount() != 3 {
		t.Fatalf("shop summary = %v, %v; want 3.0 of 3", shop, err)
	}
}

func TestUnhideReviewIsAudited(t *testing.T) {
	f := newReviewFixture(t)
	id := f.hidden(t, "L-1", 1)
	if err := f.unhide(adminCtxAs("adm-2"), id, "  wrong hide  "); err != nil {
		t.Fatal(err)
	}
	if len(f.audit.generic) != 1 {
		t.Fatalf("audit events = %+v, want one unhide", f.audit.generic)
	}
	ev := f.audit.generic[0]
	if ev.Action != "review.unhide" || ev.TargetType != "review" || ev.TargetID != id || ev.ActorID != "adm-2" ||
		len(ev.Metadata) != 4 || ev.Metadata["about_user_ids"] != "u-seed" || ev.Metadata["reason_code"] != "other" || ev.Metadata["reason"] != "wrong hide" || ev.Metadata["listing_id"] != "L-1" {
		t.Fatalf("audit event = %+v", ev)
	}
	if strings.Contains(f.logs.String(), "wrong hide") {
		t.Fatal("the reason is in the log")
	}
}

func TestUnhideReviewAuditDownKeepsTheReviewHidden(t *testing.T) {
	f := newReviewFixture(t)
	id := f.hidden(t, "L-1", 1)
	f.audit.err = errors.New("audit down")
	if err := f.unhide(adminCtx(), id, "wrong hide"); status.Code(err) != codes.Unavailable {
		t.Fatalf("err = %v, want Unavailable", err)
	}
	f.stillHidden(t, id)
}

func TestUnhideVisibleReviewIsANoOp(t *testing.T) {
	f := newReviewFixture(t)
	rev := f.seed(t, "L-1", "s-1", 4, true)
	if err := f.unhide(adminCtx(), rev.ID, "wrong hide"); err != nil {
		t.Fatal(err)
	}
	if len(f.audit.generic) != 0 {
		t.Fatalf("audit events = %+v, want none", f.audit.generic)
	}
}

func TestUnhideReviewRefusesInvalidRequests(t *testing.T) {
	f := newReviewFixture(t)
	id := f.hidden(t, "L-1", 1)
	for name, c := range map[string]struct {
		id, reason string
		want       codes.Code
	}{
		"no id":          {"", "x", codes.InvalidArgument},
		"unknown id":     {"nope", "x", codes.NotFound},
		"no reason":      {id, "", codes.InvalidArgument},
		"spaces":         {id, "  \t", codes.InvalidArgument},
		"501 characters": {id, strings.Repeat("ạ", 501), codes.InvalidArgument},
	} {
		t.Run(name, func(t *testing.T) {
			if err := f.unhide(adminCtx(), c.id, c.reason); status.Code(err) != c.want {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
	if len(f.audit.generic) != 0 {
		t.Fatalf("audit events = %+v, want none", f.audit.generic)
	}
	f.stillHidden(t, id)
	if err := f.unhide(adminCtx(), id, strings.Repeat("ạ", 500)); err != nil {
		t.Fatalf("500 characters: %v", err)
	}
}

func TestListHiddenReviews(t *testing.T) {
	f := newReviewFixture(t)
	first := f.hidden(t, "L-1", 1)
	second := f.hidden(t, "L-1", 2)
	f.seed(t, "L-1", "s-1", 5, true)
	f.hidden(t, "L-2", 1)

	cursor := ""
	var got []*engagementv1.HiddenReview
	for range 2 {
		res, err := f.h.ListHiddenReviews(adminCtx(), &engagementv1.ListHiddenReviewsRequest{
			ListingId: "L-1", Page: &commonv1.PageRequest{Cursor: cursor, PageSize: 1},
		})
		if err != nil || len(res.GetReviews()) != 1 || res.GetPage().GetTotal() != 2 {
			t.Fatalf("page = %v, %v; want 1 of 2", res, err)
		}
		if strings.Contains(res.String(), "adm-1") {
			t.Fatalf("the moderator is in the response: %v", res)
		}
		got = append(got, res.GetReviews()...)
		cursor = res.GetPage().GetNextCursor()
	}
	if cursor != "" {
		t.Fatalf("cursor after the last page = %q", cursor)
	}
	if got[0].GetReview().GetId() != second || got[1].GetReview().GetId() != first {
		t.Fatalf("order = %v, want the latest hide first", got)
	}
	if got[0].GetReason() != "spam link" || got[0].GetHiddenAt() == nil {
		t.Fatalf("row = %v, want time and reason", got[0])
	}
}

func TestListHiddenReviewsRefusesInvalidRequests(t *testing.T) {
	f := newReviewFixture(t)
	for name, req := range map[string]*engagementv1.ListHiddenReviewsRequest{
		"no listing": {},
		"bad cursor": {ListingId: "L-1", Page: &commonv1.PageRequest{Cursor: "abc"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := f.h.ListHiddenReviews(adminCtx(), req); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("err = %v, want InvalidArgument", err)
			}
		})
	}
}
