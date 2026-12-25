package rpc_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestTheQueueNamesTheSourceAndReasonOfEveryFlag(t *testing.T) {
	l := mhListing("L-1", "pending_review", modT1)
	l.ScreenFlags = []store.ScreenFlag{{Keyword: "replica"}, {Reason: "counterfeit"}, {Unreadable: true}, {}}
	f := newMHFixture(l)
	resp, err := f.h.ListModerationQueue(adminCtx(), &listingv1.ListModerationQueueRequest{})
	if err != nil || len(resp.GetItems()) == 0 {
		t.Fatalf("queue = %v, %v", resp, err)
	}
	want := &listingv1.ModerationInfo{Flags: []*listingv1.ScreenFlag{
		{Source: listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_KEYWORD, Keyword: "replica"},
		{Source: listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_AI, Reason: listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT},
		{Source: listingv1.ScreenFlagSource_SCREEN_FLAG_SOURCE_AI_UNREADABLE},
		{},
	}}
	if got := resp.GetItems()[0].GetListing().GetModeration(); !proto.Equal(got, want) {
		t.Errorf("moderation = %v, want %v", got, want)
	}
}
