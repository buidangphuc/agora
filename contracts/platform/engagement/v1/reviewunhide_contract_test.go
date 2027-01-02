package engagementv1_test

import (
	"strings"
	"testing"
)

var unhideMessages = []string{
	"UnhideReviewRequest", "UnhideReviewResponse", "ListHiddenReviewsRequest", "ListHiddenReviewsResponse", "HiddenReview",
}

func TestUnhideContractShape(t *testing.T) {
	fd, _ := tcFile(t, engProto)
	engWant(t, fd, map[string][2]string{
		"UnhideReview":      {"UnhideReviewRequest", "UnhideReviewResponse"},
		"ListHiddenReviews": {"ListHiddenReviewsRequest", "ListHiddenReviewsResponse"},
	})
	tcShape(t, fd, "UnhideReviewRequest", map[string]string{
		"review_id": "1 string", "reason": "2 string", "reason_code": "3 enum:platform.engagement.v1.UnhideReviewReason",
	})
	tcShape(t, fd, "UnhideReviewResponse", map[string]string{})
	tcShape(t, fd, "ListHiddenReviewsRequest", map[string]string{"listing_id": "1 string", "page": "2 " + engPageReq})
	tcShape(t, fd, "HiddenReview", map[string]string{
		"review": "1 message:platform.engagement.v1.Review", "hidden_at": "2 " + engTS, "reason": "3 string",
		"reason_code": "4 enum:platform.engagement.v1.HideReviewReason",
	})
	tcShape(t, fd, "ListHiddenReviewsResponse", map[string]string{
		"reviews": "1 repeated message:platform.engagement.v1.HiddenReview", "page": "2 " + engPageResp,
	})
	ev, _ := tcFile(t, evProto)
	tcShape(t, ev, "ReviewUnhidden", map[string]string{
		"review_id": "1 string", "listing_id": "2 string", "unhidden_at": "3 " + engTS,
	})
}

func TestUnhideContractNamesNoModerator(t *testing.T) {
	fd, _ := tcFile(t, engProto)
	ev, _ := tcFile(t, evProto)
	names := []string{}
	for _, m := range unhideMessages {
		fields := tcMsg(t, fd, m).Fields()
		for i := range fields.Len() {
			names = append(names, m+"."+string(fields.Get(i).Name()))
		}
	}
	fields := tcMsg(t, ev, "ReviewUnhidden").Fields()
	for i := range fields.Len() {
		names = append(names, "ReviewUnhidden."+string(fields.Get(i).Name()))
	}
	for _, name := range names {
		for _, word := range []string{"hidden_by", "moderator", "admin", "actor"} {
			if strings.Contains(name, word) {
				t.Errorf("%s names the moderator", name)
			}
		}
	}
}
