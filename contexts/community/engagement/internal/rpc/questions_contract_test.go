package rpc_test

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func TestAskQuestionIsListed(t *testing.T) {
	h := newHandler(t, deps{})
	ask := &engagementv1.AskQuestionRequest{ListingId: "L-1", QuestionText: "Còn size M không?"}
	res, err := h.AskQuestion(userCtx("buyer-1"), ask)
	if err != nil {
		t.Fatalf("AskQuestion: %v", err)
	}
	q := res.GetQuestion()
	if q.GetId() == "" || q.GetListingId() != "L-1" || q.GetUserId() != "buyer-1" || q.GetQuestionText() != "Còn size M không?" ||
		time.Since(q.GetCreatedAt().AsTime()) > time.Minute {
		t.Fatalf("question = %v", q)
	}
	if _, err := h.AskQuestion(anonCtx(), ask); status.Code(err) != codes.Unauthenticated {
		t.Errorf("anonymous AskQuestion = %v, want Unauthenticated", err)
	}

	list := func(listing string) []*engagementv1.ProductQuestion {
		t.Helper()
		res, err := h.ListQuestionsByListing(anonCtx(), &engagementv1.ListQuestionsByListingRequest{ListingId: listing})
		if err != nil {
			t.Fatalf("ListQuestionsByListing: %v", err)
		}
		return res.GetQuestions()
	}
	if got := list("L-1"); len(got) != 1 || !proto.Equal(got[0], q) {
		t.Errorf("questions of L-1 = %v, want only %v", got, q)
	}
	if got := list("L-2"); len(got) != 0 {
		t.Errorf("questions of L-2 = %v, want none", got)
	}
}
