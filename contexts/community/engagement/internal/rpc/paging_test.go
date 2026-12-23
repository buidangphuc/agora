package rpc_test

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

// Scenario: Engagement SDK: Question page size is capped at 100
func TestListQuestionsPageSizeClamped(t *testing.T) {
	qa := engagement.NewQAService(storetest.NewFakeQARepository(), nil)
	h := newHandler(t, deps{qa: qa})
	for i := 0; i < 150; i++ {
		if _, err := qa.AskQuestion(context.Background(), "l-1", fmt.Sprintf("u-%d", i), fmt.Sprintf("question %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for size, want := range map[int32]int{0: 20, 100: 100, 101: 100} {
		res, err := h.ListQuestionsByListing(context.Background(), &engagementv1.ListQuestionsByListingRequest{
			ListingId: "l-1", Page: &commonv1.PageRequest{PageSize: size},
		})
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if got := len(res.GetQuestions()); got != want {
			t.Fatalf("size %d: %d items, want %d", size, got, want)
		}
		if got := res.GetPage().GetTotal(); got != 150 {
			t.Fatalf("size %d: total %d, want 150", size, got)
		}
	}
}

// Scenario: Engagement SDK: Malformed report cursor is rejected
func TestListReportsMalformedCursor(t *testing.T) {
	h := newHandler(t, deps{})
	for _, c := range []string{"abc", "-1"} {
		_, err := h.ListReports(adminCtx(), &engagementv1.ListReportsRequest{Page: &commonv1.PageRequest{Cursor: c}})
		st := status.Convert(err)
		if st.Code() != codes.InvalidArgument || st.Message() != "invalid cursor" {
			t.Fatalf("cursor %q: got %v %q, want InvalidArgument \"invalid cursor\"", c, st.Code(), st.Message())
		}
	}
}

// Scenario: Engagement SDK: Malformed dispute cursor stays Internal
func TestListDisputesMalformedCursorStaysInternal(t *testing.T) {
	h := newHandler(t, deps{})
	_, err := h.ListDisputes(adminCtx(), &engagementv1.ListDisputesRequest{Page: &commonv1.PageRequest{Cursor: "%%%"}})
	st := status.Convert(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("got %v %q, want Internal \"internal error\"", st.Code(), st.Message())
	}
}

func askQuestions(t *testing.T, qa *engagement.QAService, listing string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := qa.AskQuestion(context.Background(), listing, fmt.Sprintf("u-%d", i), fmt.Sprintf("question %d", i)); err != nil {
			t.Fatal(err)
		}
	}
}

// Scenario: Engagement SDK: Questions page forward through every row
func TestListQuestionsPagesThroughAllRows(t *testing.T) {
	qa := engagement.NewQAService(storetest.NewFakeQARepository(), nil)
	h := newHandler(t, deps{qa: qa})
	askQuestions(t, qa, "l-1", 250)
	seen := map[string]bool{}
	cursor := ""
	wantSizes := []int{100, 100, 50}
	wantNext := []string{"100", "200", ""}
	for i := range wantSizes {
		res, err := h.ListQuestionsByListing(context.Background(), &engagementv1.ListQuestionsByListingRequest{
			ListingId: "l-1", Page: &commonv1.PageRequest{PageSize: 100, Cursor: cursor},
		})
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		if got := len(res.GetQuestions()); got != wantSizes[i] {
			t.Fatalf("page %d: %d items, want %d", i, got, wantSizes[i])
		}
		for _, q := range res.GetQuestions() {
			if seen[q.GetId()] {
				t.Fatalf("page %d: question %s repeated", i, q.GetId())
			}
			seen[q.GetId()] = true
		}
		if got := res.GetPage().GetNextCursor(); got != wantNext[i] {
			t.Fatalf("page %d: next_cursor %q, want %q", i, got, wantNext[i])
		}
		if got := res.GetPage().GetTotal(); got != 250 {
			t.Fatalf("page %d: total %d, want 250", i, got)
		}
		cursor = res.GetPage().GetNextCursor()
	}
	if len(seen) != 250 {
		t.Fatalf("distinct questions = %d, want 250", len(seen))
	}
}

// Scenario: Engagement SDK: A question cursor at the end returns an empty page
func TestListQuestionsCursorAtEndIsEmpty(t *testing.T) {
	qa := engagement.NewQAService(storetest.NewFakeQARepository(), nil)
	h := newHandler(t, deps{qa: qa})
	askQuestions(t, qa, "l-1", 20)
	res, err := h.ListQuestionsByListing(context.Background(), &engagementv1.ListQuestionsByListingRequest{
		ListingId: "l-1", Page: &commonv1.PageRequest{Cursor: "20"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GetQuestions()) != 0 || res.GetPage().GetNextCursor() != "" || res.GetPage().GetTotal() != 20 {
		t.Fatalf("got %d questions, next %q, total %d; want 0, empty, 20", len(res.GetQuestions()), res.GetPage().GetNextCursor(), res.GetPage().GetTotal())
	}
}

// Scenario: Engagement SDK: Malformed question cursor is rejected
func TestListQuestionsRejectsMalformedCursor(t *testing.T) {
	h := newHandler(t, deps{})
	for _, c := range []string{"abc", "-1"} {
		_, err := h.ListQuestionsByListing(context.Background(), &engagementv1.ListQuestionsByListingRequest{
			ListingId: "l-1", Page: &commonv1.PageRequest{Cursor: c},
		})
		st := status.Convert(err)
		if st.Code() != codes.InvalidArgument || st.Message() != "invalid page cursor" {
			t.Fatalf("cursor %q: got %v %q, want InvalidArgument \"invalid page cursor\"", c, st.Code(), st.Message())
		}
	}
}
