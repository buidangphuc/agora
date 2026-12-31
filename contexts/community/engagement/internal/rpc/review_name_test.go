package rpc_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func TestCreateReviewStoresTheDisplayName(t *testing.T) {
	orders := &reviewVerifier{orders: map[string]string{"buyer-named|order-1|L-1": "seller-1", "buyer-nameless|order-2|L-1": "seller-1"}}
	h := newHandler(t, deps{
		reviews: engagement.NewReviewService(storetest.NewFakeReviewRepository(), orders, permissiveGate(), discardLogger()),
		names:   fakeNames{"buyer-named": "An"},
	})
	want := map[string]string{"buyer-named": "An", "buyer-nameless": ""}
	for buyer, order := range map[string]string{"buyer-named": "order-1", "buyer-nameless": "order-2"} {
		if _, err := h.CreateReview(userCtx(buyer), createReviewReq("L-1", order, 5)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := h.ListReviews(userCtx("anyone"), &engagementv1.ListReviewsRequest{ListingId: "L-1"})
	if err != nil || len(res.GetReviews()) != 2 {
		t.Fatalf("reviews = %v, %v, want 2", res.GetReviews(), err)
	}
	for _, r := range res.GetReviews() {
		if r.GetUserName() != want[r.GetUserId()] {
			t.Errorf("review of %s is signed %q, want %q", r.GetUserId(), r.GetUserName(), want[r.GetUserId()])
		}
	}
}

func TestListReviewsMarksAnErasedAuthor(t *testing.T) {
	repo := storetest.NewFakeReviewRepository()
	orders := &reviewVerifier{orders: map[string]string{"erased|order-1|L-1": "seller-1", "buyer-kept|order-2|L-1": "seller-1"}}
	h := newHandler(t, deps{
		reviews: engagement.NewReviewService(repo, orders, permissiveGate(), discardLogger()),
		names:   fakeNames{"buyer-kept": "An"},
	})
	for buyer, order := range map[string]string{"erased": "order-1", "buyer-kept": "order-2"} {
		if _, err := h.CreateReview(userCtx(buyer), createReviewReq("L-1", order, 5)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := h.ListReviews(userCtx("anyone"), &engagementv1.ListReviewsRequest{ListingId: "L-1"})
	if err != nil || len(res.GetReviews()) != 2 {
		t.Fatalf("reviews = %v, %v, want 2", res.GetReviews(), err)
	}
	for _, r := range res.GetReviews() {
		if want := r.GetUserId() == "erased"; r.GetAuthorErased() != want {
			t.Errorf("review of %s has author_erased %v, want %v", r.GetUserId(), r.GetAuthorErased(), want)
		}
	}
}
