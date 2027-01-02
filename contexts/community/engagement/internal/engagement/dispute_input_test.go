package engagement_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

const pictureKey = "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"

// Scenario: Dispute input: Each limit holds on both sides
func TestTheInputOfADisputeIsCheckedAtItsLimits(t *testing.T) {
	keys := func(n int) []string { return slices.Repeat([]string{pictureKey}, n) }
	id64 := strings.Repeat("đ", 64)
	for _, c := range []struct {
		name string
		edit func(*engagement.DisputeInput)
		want error
	}{
		{"valid", func(*engagement.DisputeInput) {}, nil},
		{"order id blank", func(in *engagement.DisputeInput) { in.OrderID = "  " }, engagement.ErrEmptyOrderID},
		{"return id blank", func(in *engagement.DisputeInput) { in.ReturnID = " " }, engagement.ErrEmptyReturnID},
		{"ids of 64", func(in *engagement.DisputeInput) { in.OrderID, in.ReturnID = id64, id64 }, nil},
		{"order id of 65", func(in *engagement.DisputeInput) { in.OrderID = id64 + "a" }, engagement.ErrDisputeIDTooLong},
		{"return id of 65", func(in *engagement.DisputeInput) { in.ReturnID = id64 + "a" }, engagement.ErrDisputeIDTooLong},
		{"reason blank", func(in *engagement.DisputeInput) { in.Reason = " \n " }, engagement.ErrDisputeNoteRequired},
		{"reason of 1000", func(in *engagement.DisputeInput) { in.Reason = strings.Repeat("ệ", 1000) }, nil},
		{"reason of 1001", func(in *engagement.DisputeInput) { in.Reason = strings.Repeat("ệ", 1001) }, engagement.ErrDisputeReasonTooLong},
		{"5 keys and blanks", func(in *engagement.DisputeInput) { in.EvidenceURLs = append(keys(5), "", "  ") }, nil},
		{"6 keys", func(in *engagement.DisputeInput) { in.EvidenceURLs = keys(6) }, engagement.ErrTooManyEvidence},
		{"an address", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"https://e/1"} }, engagement.ErrPictureKeyInvalid},
		{"no code", func(in *engagement.DisputeInput) { in.ReasonCode = 0 }, engagement.ErrDisputeCodeRequired},
		{"a code and no words", func(in *engagement.DisputeInput) {
			in.ReasonCode, in.Reason = engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, ""
		}, nil},
		{"NUL in reason", func(in *engagement.DisputeInput) { in.Reason = "a\x00b" }, engagement.ErrDisputeTextInvalid},
		{"NUL in id", func(in *engagement.DisputeInput) { in.OrderID = "a\x00" }, engagement.ErrDisputeTextInvalid},
		{"bad UTF-8 in reason", func(in *engagement.DisputeInput) { in.Reason = "a\xff" }, engagement.ErrDisputeTextInvalid},
		{"bad UTF-8 in link", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{pictureKey + "\xff"} }, engagement.ErrDisputeTextInvalid},
	} {
		in := engagement.DisputeInput{OrderID: "o-1", ReturnID: "r-1", BuyerID: "buyer-1", Reason: "broken", ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER}
		c.edit(&in)
		if _, err := engagement.CheckDispute(in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestTheCheckedInputOfADisputeIsTrimmed(t *testing.T) {
	got, err := engagement.CheckDispute(engagement.DisputeInput{
		ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER,
		OrderID:    " o-1 ", ReturnID: " r-1\n", BuyerID: "buyer-1", Reason: "  broken ",
		EvidenceURLs: []string{" " + pictureKey + " ", " "},
	})
	if err != nil || got.OrderID != "o-1" || got.ReturnID != "r-1" || got.Reason != "broken" || got.BuyerID != "buyer-1" ||
		!slices.Equal(got.EvidenceURLs, []string{pictureKey}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
