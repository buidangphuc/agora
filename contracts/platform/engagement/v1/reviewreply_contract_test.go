package engagementv1_test

import (
	"strings"
	"testing"
)

func TestReplyContractShape(t *testing.T) {
	fd, _ := tcFile(t, engProto)
	engWant(t, fd, map[string][2]string{"ReplyToReview": {"ReplyToReviewRequest", "ReplyToReviewResponse"}})
	const reply = "message:platform.engagement.v1.ReviewReply"
	tcShape(t, fd, "ReplyToReviewRequest", map[string]string{"review_id": "1 string", "body": "2 string"})
	tcShape(t, fd, "ReplyToReviewResponse", map[string]string{"reply": "1 " + reply})
	tcShape(t, fd, "ReviewReply", map[string]string{"body": "1 string", "created_at": "2 " + engTS})
	if f := tcFld(t, tcMsg(t, fd, "Review"), "reply"); f.Number() != 12 || tcKind(f) != reply {
		t.Errorf("Review.reply = %d %s, want 12 %s", f.Number(), tcKind(f), reply)
	}
	for _, m := range []string{"ReplyToReviewRequest", "ReviewReply"} {
		fields := tcMsg(t, fd, m).Fields()
		for i := range fields.Len() {
			if name := string(fields.Get(i).Name()); strings.Contains(name, "seller") || strings.Contains(name, "user") {
				t.Errorf("%s.%s names an account", m, name)
			}
		}
	}
}
