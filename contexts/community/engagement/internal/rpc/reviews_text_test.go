package rpc_test

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func requireTextRefused(t *testing.T, err error) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == "REVIEW_TEXT_REFUSED" && info.GetDomain() == "engagement" {
			return
		}
	}
	t.Fatalf("details = %v, want the reason REVIEW_TEXT_REFUSED of engagement", st.Details())
}

func TestReviewWithAPhoneNumberIsRefused(t *testing.T) {
	f := newReviewFixture(t)
	f.verifier.orders["buyer-1|o-1|L-1"] = "s-1"
	req := createReviewReq("L-1", "o-1", 5)
	req.Comment = "Gọi mình 0912 345 678 nhé"
	_, err := f.h.CreateReview(userCtx("buyer-1"), req)
	requireTextRefused(t, err)
	if f.verifier.calls != 0 || f.count("L-1") != 0 {
		t.Fatalf("order asked %d times, %d reviews stored; want neither", f.verifier.calls, f.count("L-1"))
	}
	if strings.Contains(f.logs.String(), "345 678") || strings.Contains(err.Error(), "345 678") {
		t.Fatal("the refused text is in the log or in the error")
	}
}

func TestNoCallChangesAPostedReview(t *testing.T) {
	methods := engagementv1.File_platform_engagement_v1_engagement_proto.Services().ByName("EngagementService").Methods()
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		for _, verb := range []string{"Update", "Edit", "Delete", "Remove"} {
			if strings.HasPrefix(name, verb) && strings.Contains(name, "Review") {
				t.Errorf("%s changes a review", name)
			}
		}
	}

	f := newReviewFixture(t)
	f.verifier.orders["buyer-1|o-1|L-1"] = "s-1"
	first := createReviewReq("L-1", "o-1", 5)
	first.Comment = "Rất tốt"
	if _, err := f.h.CreateReview(userCtx("buyer-1"), first); err != nil {
		t.Fatal(err)
	}
	second := createReviewReq("L-1", "o-1", 1)
	second.Comment = "Đổi ý"
	if _, err := f.h.CreateReview(userCtx("buyer-1"), second); status.Code(err) != codes.AlreadyExists {
		t.Fatalf("second review: %v, want AlreadyExists", err)
	}
	got, err := f.h.ListReviews(t.Context(), &engagementv1.ListReviewsRequest{ListingId: "L-1"})
	if err != nil || len(got.GetReviews()) != 1 || got.GetReviews()[0].GetRating() != 5 || got.GetReviews()[0].GetComment() != "Rất tốt" {
		t.Fatalf("reviews = %v, %v; want the first one unchanged", got, err)
	}
}
