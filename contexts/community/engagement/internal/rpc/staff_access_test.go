package rpc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func staffMember(permissions ...string) context.Context {
	return principalCtx("m-1", auth.TypeUser, append(append([]string{}, userScopes...), permissions...)...)
}

var reportAndReviewNames = []string{staffperm.ReportView, staffperm.ReportDecide, staffperm.ReviewView, staffperm.ReviewHide}

func TestEachReportAndReviewCallNeedsItsPermission(t *testing.T) {
	calls := []struct {
		name, permission string
		prepare          func(t *testing.T) func(ctx context.Context) error
	}{
		{"ListReports", staffperm.ReportView, func(t *testing.T) func(context.Context) error {
			f := newReportFixture(t)
			return func(ctx context.Context) error {
				_, err := f.h.ListReports(ctx, &engagementv1.ListReportsRequest{})
				return err
			}
		}},
		{"ResolveReport", staffperm.ReportDecide, func(t *testing.T) func(context.Context) error {
			f := newReportFixture(t)
			f.seedOpen("rp-1", "L-1", time.Now())
			return func(ctx context.Context) error {
				_, err := f.resolve(ctx, "rp-1", engagementv1.ReportStatus_REPORT_STATUS_ACTIONED, "n")
				return err
			}
		}},
		{"ListHiddenReviews", staffperm.ReviewView, func(t *testing.T) func(context.Context) error {
			f := newReviewFixture(t)
			return func(ctx context.Context) error {
				_, err := f.h.ListHiddenReviews(ctx, &engagementv1.ListHiddenReviewsRequest{ListingId: "L-1"})
				return err
			}
		}},
		{"HideReview", staffperm.ReviewHide, func(t *testing.T) func(context.Context) error {
			f := newReviewFixture(t)
			r := f.seed(t, "L-1", "s-1", 1, true)
			return func(ctx context.Context) error {
				_, err := f.hide(ctx, r.ID, "spam")
				return err
			}
		}},
		{"UnhideReview", staffperm.ReviewHide, func(t *testing.T) func(context.Context) error {
			f := newReviewFixture(t)
			r := f.seed(t, "L-1", "s-1", 1, true)
			return func(ctx context.Context) error { return f.unhide(ctx, r.ID, "wrong hide") }
		}},
	}
	refused := map[string]context.Context{
		"visitor":          anonCtx(),
		"buyer":            userCtx("buyer-1"),
		"admin scope only": principalCtx("admin-1", auth.TypeUser, append(append([]string{}, userScopes...), "admin")...),
		"service":          principalCtx("service-x", auth.TypeService, reportAndReviewNames...),
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			call := c.prepare(t)
			for who, ctx := range refused {
				want := codes.PermissionDenied
				if who == "visitor" {
					want = codes.Unauthenticated
				}
				if err := call(ctx); status.Code(err) != want {
					t.Errorf("%s by %s = %v, want %v", c.name, who, err, want)
				}
			}
			for _, held := range append([]string{staffperm.ModerationDecide}, reportAndReviewNames...) {
				if held == c.permission {
					continue
				}
				if err := call(staffMember(held)); status.Code(err) != codes.PermissionDenied {
					t.Errorf("%s by a member with %s = %v, want permission denied", c.name, held, err)
				}
			}
			if err := call(staffMember(c.permission)); err != nil {
				t.Errorf("%s by a member with %s: %v", c.name, c.permission, err)
			}
		})
	}
}

func TestStaffReportAndReviewCallsAreAuditedFirst(t *testing.T) {
	reports := newReportFixture(t)
	reports.seedOpen("rp-1", "L-1", time.Now())
	reports.seedOpen("rp-2", "L-1", time.Now())
	reviews := newReviewFixture(t)
	shown := reviews.seed(t, "L-1", "s-1", 1, true)
	other := reviews.seed(t, "L-1", "s-1", 2, true)
	decide := staffMember(staffperm.ReportDecide)
	hide := staffMember(staffperm.ReviewHide)

	if _, err := reports.resolve(decide, "rp-1", engagementv1.ReportStatus_REPORT_STATUS_ACTIONED, "n"); err != nil {
		t.Fatalf("ResolveReport: %v", err)
	}
	if len(reports.audit.calls) != 1 || reports.audit.calls[0].actor != "m-1" || reports.audit.calls[0].report != "rp-1" {
		t.Fatalf("report audit = %+v", reports.audit.calls)
	}
	if _, err := reviews.hide(hide, shown.ID, "spam"); err != nil {
		t.Fatalf("HideReview: %v", err)
	}
	if len(reviews.audit.events) != 1 || reviews.audit.events[0].actor != "m-1" || reviews.audit.events[0].review != shown.ID {
		t.Fatalf("hide audit = %+v", reviews.audit.events)
	}
	if err := reviews.unhide(hide, shown.ID, "wrong hide"); err != nil {
		t.Fatalf("UnhideReview: %v", err)
	}
	if len(reviews.audit.generic) != 1 || reviews.audit.generic[0].ActorID != "m-1" || reviews.audit.generic[0].TargetID != shown.ID {
		t.Fatalf("unhide audit = %+v", reviews.audit.generic)
	}

	if _, err := reviews.hide(hide, shown.ID, "spam"); err != nil {
		t.Fatalf("HideReview again: %v", err)
	}
	reports.audit.err = errors.New("audit down")
	reviews.audit.err = errors.New("audit down")
	if _, err := reports.resolve(decide, "rp-2", engagementv1.ReportStatus_REPORT_STATUS_ACTIONED, "n"); status.Code(err) != codes.Unavailable {
		t.Errorf("ResolveReport with audit down = %v, want unavailable", err)
	}
	reports.stillOpen(t, "rp-2")
	if _, err := reviews.hide(hide, other.ID, "spam"); status.Code(err) != codes.Unavailable {
		t.Errorf("HideReview with audit down = %v, want unavailable", err)
	}
	reviews.stillVisible(t.Context(), t, other.ID)
	if err := reviews.unhide(hide, shown.ID, "wrong hide"); status.Code(err) != codes.Unavailable {
		t.Errorf("UnhideReview with audit down = %v, want unavailable", err)
	}
	reviews.stillHidden(t, shown.ID)
}

func TestModeratorsDoNotOpenDisputes(t *testing.T) {
	f, id := newFixture(t.Context(), t)
	all := staffMember(append([]string{staffperm.ModerationView, staffperm.ModerationDecide}, reportAndReviewNames...)...)
	if _, err := f.h.ListDisputes(all, &engagementv1.ListDisputesRequest{}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("ListDisputes = %v, want permission denied", err)
	}
	if _, err := f.h.ResolveDispute(all, &engagementv1.ResolveDisputeRequest{DisputeId: id, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("ResolveDispute = %v, want permission denied", err)
	}
	if _, err := f.h.GetDispute(all, &engagementv1.GetDisputeRequest{DisputeId: id}); status.Code(err) != codes.NotFound {
		t.Errorf("GetDispute = %v, want not found", err)
	}
}
