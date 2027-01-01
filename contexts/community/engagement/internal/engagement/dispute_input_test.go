package engagement_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
)

// Scenario: Dispute input: Each limit holds on both sides
func TestTheInputOfADisputeIsCheckedAtItsLimits(t *testing.T) {
	link := func(n int) string { return "https://e/" + strings.Repeat("a", n-len("https://e/")) }
	links := func(n int) []string { return slices.Repeat([]string{"https://e/1"}, n) }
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
		{"reason blank", func(in *engagement.DisputeInput) { in.Reason = " \n " }, engagement.ErrEmptyReason},
		{"reason of 1000", func(in *engagement.DisputeInput) { in.Reason = strings.Repeat("ệ", 1000) }, nil},
		{"reason of 1001", func(in *engagement.DisputeInput) { in.Reason = strings.Repeat("ệ", 1001) }, engagement.ErrDisputeReasonTooLong},
		{"10 links and blanks", func(in *engagement.DisputeInput) { in.EvidenceURLs = append(links(10), "", "  ") }, nil},
		{"11 links", func(in *engagement.DisputeInput) { in.EvidenceURLs = links(11) }, engagement.ErrTooManyEvidenceLinks},
		{"link of 500", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{link(500)} }, nil},
		{"link of 501", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{link(501)} }, engagement.ErrEvidenceLinkInvalid},
		{"http link", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"http://e/1"} }, nil},
		{"other scheme", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"ftp://e/1"} }, engagement.ErrEvidenceLinkInvalid},
		{"no host", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"https:///1"} }, engagement.ErrEvidenceLinkInvalid},
		{"only a port", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"https://:80/1"} }, engagement.ErrEvidenceLinkInvalid},
		{"not an address", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"://"} }, engagement.ErrEvidenceLinkInvalid},
		{"NUL in reason", func(in *engagement.DisputeInput) { in.Reason = "a\x00b" }, engagement.ErrDisputeTextInvalid},
		{"NUL in id", func(in *engagement.DisputeInput) { in.OrderID = "a\x00" }, engagement.ErrDisputeTextInvalid},
		{"bad UTF-8 in reason", func(in *engagement.DisputeInput) { in.Reason = "a\xff" }, engagement.ErrDisputeTextInvalid},
		{"bad UTF-8 in link", func(in *engagement.DisputeInput) { in.EvidenceURLs = []string{"https://e/\xff"} }, engagement.ErrDisputeTextInvalid},
	} {
		in := engagement.DisputeInput{OrderID: "o-1", ReturnID: "r-1", BuyerID: "buyer-1", Reason: "broken"}
		c.edit(&in)
		if _, err := engagement.CheckDispute(in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestTheCheckedInputOfADisputeIsTrimmed(t *testing.T) {
	got, err := engagement.CheckDispute(engagement.DisputeInput{
		OrderID: " o-1 ", ReturnID: " r-1\n", BuyerID: "buyer-1", Reason: "  broken ",
		EvidenceURLs: []string{" https://e/1 ", " "},
	})
	if err != nil || got.OrderID != "o-1" || got.ReturnID != "r-1" || got.Reason != "broken" || got.BuyerID != "buyer-1" ||
		!slices.Equal(got.EvidenceURLs, []string{"https://e/1"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
