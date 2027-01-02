package rpc_test

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const pictureKey = "0f8fad5b-d9cb-469f-a165-70867728950e.jpg"

func pictures(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = pictureKey
	}
	return out
}

func assertRefused(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code {
		t.Fatalf("code = %v (%v), want %v", st.Code(), err, code)
	}
	if reason == "" {
		return
	}
	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.GetReason() != reason || info.GetDomain() != "engagement" {
			t.Fatalf("reason = %s/%s, want engagement/%s", info.GetDomain(), info.GetReason(), reason)
		}
		for key, want := range metadata {
			if got := info.GetMetadata()[key]; got != want {
				t.Errorf("metadata %s = %q, want %q", key, got, want)
			}
		}
		return
	}
	t.Fatalf("no ErrorInfo on %v, want %s", err, reason)
}

func TestHidingAReviewNeedsACodeAndOtherNeedsANote(t *testing.T) {
	f := newReviewFixture(t)
	rev := f.seed(t, "l-1", "seller-1", 5, true)
	hide := func(code engagementv1.HideReviewReason, note string) error {
		_, err := f.h.HideReview(adminCtx(), &engagementv1.HideReviewRequest{ReviewId: rev.ID, ReasonCode: code, Reason: note})
		return err
	}

	assertRefused(t, hide(engagementv1.HideReviewReason_HIDE_REVIEW_REASON_UNSPECIFIED, "note"), codes.InvalidArgument, "", nil)
	assertRefused(t, hide(engagementv1.HideReviewReason_HIDE_REVIEW_REASON_OTHER, "  "), codes.InvalidArgument, "MODERATION_NOTE_REQUIRED", nil)
	assertRefused(t, hide(engagementv1.HideReviewReason_HIDE_REVIEW_REASON_SPAM, strings.Repeat("é", 501)), codes.InvalidArgument,
		"MODERATION_NOTE_TOO_LONG", map[string]string{"limit": "500"})

	if err := hide(engagementv1.HideReviewReason_HIDE_REVIEW_REASON_PERSONAL_DATA, ""); err != nil {
		t.Fatalf("a code without a note: %v", err)
	}
	hidden, err := f.h.ListHiddenReviews(adminCtx(), &engagementv1.ListHiddenReviewsRequest{ListingId: "l-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := hidden.GetReviews()[0].GetReasonCode(); got != engagementv1.HideReviewReason_HIDE_REVIEW_REASON_PERSONAL_DATA {
		t.Errorf("stored code = %v", got)
	}
	if got := f.audit.events[0].reason; got != "" {
		t.Errorf("audited note = %q", got)
	}

	show := func(code engagementv1.UnhideReviewReason, note string) error {
		_, err := f.h.UnhideReview(adminCtx(), &engagementv1.UnhideReviewRequest{ReviewId: rev.ID, ReasonCode: code, Reason: note})
		return err
	}
	assertRefused(t, show(engagementv1.UnhideReviewReason_UNHIDE_REVIEW_REASON_UNSPECIFIED, "note"), codes.InvalidArgument, "", nil)
	assertRefused(t, show(engagementv1.UnhideReviewReason_UNHIDE_REVIEW_REASON_OTHER, ""), codes.InvalidArgument, "MODERATION_NOTE_REQUIRED", nil)
	if err := show(engagementv1.UnhideReviewReason_UNHIDE_REVIEW_REASON_APPEAL_ACCEPTED, ""); err != nil {
		t.Fatal(err)
	}
	if got := f.audit.generic[0].Metadata["reason_code"]; got != "appeal_accepted" {
		t.Errorf("audited code = %q", got)
	}
}

func TestADisputeNeedsACodeAndOtherNeedsWords(t *testing.T) {
	f := newEscFixture(t)
	open := func(code engagementv1.DisputeReason, words string, evidence []string) (*engagementv1.CreateDisputeResponse, error) {
		return f.h.CreateDispute(userCtx("buyer-1"), &engagementv1.CreateDisputeRequest{
			OrderId: "o-1", ReturnId: "r-1", ReasonCode: code, Reason: words, EvidenceUrls: evidence,
		})
	}
	_, err := open(engagementv1.DisputeReason_DISPUTE_REASON_UNSPECIFIED, "words", nil)
	assertRefused(t, err, codes.InvalidArgument, "", nil)
	_, err = open(engagementv1.DisputeReason_DISPUTE_REASON_OTHER, " ", nil)
	assertRefused(t, err, codes.InvalidArgument, "DISPUTE_NOTE_REQUIRED", nil)
	_, err = open(engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, strings.Repeat("é", 1001), nil)
	assertRefused(t, err, codes.InvalidArgument, "DISPUTE_NOTE_TOO_LONG", map[string]string{"limit": "1000"})
	_, err = open(engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, "", pictures(6))
	assertRefused(t, err, codes.InvalidArgument, "EVIDENCE_TOO_MANY", map[string]string{"limit": "5"})
	_, err = open(engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, "", []string{"https://x.test/a.jpg"})
	assertRefused(t, err, codes.InvalidArgument, "", nil)

	res, err := open(engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, "", pictures(5))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetDispute().GetReasonCode(); got != engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED {
		t.Errorf("code = %v", got)
	}
}

func TestTheSellerOfTheOrderReadsTheBuyersReasonAndNothingElseTyped(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{
		ReturnID: "r-1", ClaimantID: "buyer-1", DefendantID: "seller-1", ReasonCode: "WRONG_ITEM", Reason: "sai màu",
		EvidenceURLs: []string{pictureKey}, Resolution: "ghi chú nội bộ", Status: store.DisputeStatusResolved, Ruling: rulingBuyer,
	})
	got, err := f.h.GetDispute(userCtx("seller-1"), &engagementv1.GetDisputeRequest{DisputeId: id})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := f.h.ListOrderDisputes(userCtx("seller-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []*engagementv1.Dispute{got.GetDispute(), listed.GetDisputes()[0]} {
		if d.GetReasonCode() != engagementv1.DisputeReason_DISPUTE_REASON_WRONG_ITEM || d.GetReason() != "sai màu" {
			t.Errorf("seller reads code %v words %q", d.GetReasonCode(), d.GetReason())
		}
		if d.GetRuling() != rulingBuyer || d.GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED {
			t.Errorf("seller reads %v %v", d.GetStatus(), d.GetRuling())
		}
		if len(d.GetEvidenceUrls()) != 0 || d.GetResolution() != "" {
			t.Errorf("seller reads pictures %v note %q", d.GetEvidenceUrls(), d.GetResolution())
		}
	}

	_, err = f.h.GetDispute(userCtx("seller-2"), &engagementv1.GetDisputeRequest{DisputeId: id})
	assertRefused(t, err, codes.NotFound, "", nil)
	_, err = f.h.ListOrderDisputes(userCtx("seller-2"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	assertRefused(t, err, codes.PermissionDenied, "", nil)
	_, err = f.h.GetDispute(principalCtx("seller-1", "user"), &engagementv1.GetDisputeRequest{DisputeId: id})
	assertRefused(t, err, codes.PermissionDenied, "", nil)
}

func TestTypedTextHasOneLimitPerPlace(t *testing.T) {
	f := newReviewFixture(t)
	f.verifier.orders["buyer-1|o-1|l-1"] = "seller-1"
	review := func(comment string, media []string) error {
		_, err := f.h.CreateReview(userCtx("buyer-1"), &engagementv1.CreateReviewRequest{
			ListingId: "l-1", OrderId: "o-1", Rating: 5, Comment: comment, MediaUrls: media,
		})
		return err
	}
	assertRefused(t, review(strings.Repeat("é", 2001), nil), codes.InvalidArgument, "REVIEW_COMMENT_TOO_LONG", map[string]string{"limit": "2000"})
	assertRefused(t, review("", pictures(6)), codes.InvalidArgument, "REVIEW_PICTURES_TOO_MANY", map[string]string{"limit": "5"})
	assertRefused(t, review("", []string{"https://x.test/a.jpg"}), codes.InvalidArgument, "", nil)
	if err := review(strings.Repeat("é", 2000), pictures(5)); err != nil {
		t.Fatal(err)
	}

	h := newHandler(t, deps{})
	ask := func(text string) (*engagementv1.AskQuestionResponse, error) {
		return h.AskQuestion(userCtx("u-1"), &engagementv1.AskQuestionRequest{ListingId: "l-1", QuestionText: text})
	}
	_, err := ask(strings.Repeat("é", 1001))
	assertRefused(t, err, codes.InvalidArgument, "QUESTION_TOO_LONG", map[string]string{"limit": "1000"})
	_, err = ask("gọi cho mình 0912345678")
	assertRefused(t, err, codes.InvalidArgument, "QA_TEXT_REFUSED", nil)
	if _, err := ask("Size 03 04 05 06 07 08 còn không"); err != nil {
		t.Fatal(err)
	}
	q, err := ask(strings.Repeat("é", 1000))
	if err != nil {
		t.Fatal(err)
	}
	answer := func(text string) error {
		_, err := h.AnswerQuestion(userCtx("u-2"), &engagementv1.AnswerQuestionRequest{QuestionId: q.GetQuestion().GetId(), AnswerText: text})
		return err
	}
	assertRefused(t, answer(strings.Repeat("é", 1001)), codes.InvalidArgument, "ANSWER_TOO_LONG", map[string]string{"limit": "1000"})
	assertRefused(t, answer("xem tại www.example.com"), codes.InvalidArgument, "QA_TEXT_REFUSED", nil)

	_, err = h.CreateCollection(userCtx("u-1"), &engagementv1.CreateCollectionRequest{Name: strings.Repeat("é", 81)})
	assertRefused(t, err, codes.InvalidArgument, "COLLECTION_NAME_TOO_LONG", map[string]string{"limit": "80"})
	_, err = h.CreateCollection(userCtx("u-1"), &engagementv1.CreateCollectionRequest{Name: "   "})
	assertRefused(t, err, codes.InvalidArgument, "", nil)
}

func TestAResolutionHasALimit(t *testing.T) {
	f := newEscFixture(t)
	id := f.seed(t, store.Dispute{ReturnID: "r-1", ClaimantID: "buyer-1", DefendantID: "seller-1"})
	resolve := func(note string) error {
		_, err := f.h.ResolveDispute(adminCtx(), &engagementv1.ResolveDisputeRequest{
			DisputeId: id, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING, Resolution: note,
		})
		return err
	}
	assertRefused(t, resolve(strings.Repeat("é", 1001)), codes.InvalidArgument, "RESOLUTION_TOO_LONG", map[string]string{"limit": "1000"})
	if err := resolve(strings.Repeat("é", 1000)); err != nil {
		t.Fatal(err)
	}
}

func TestStateRefusalsCarryAReason(t *testing.T) {
	f := newReviewFixture(t)
	create := func() error {
		_, err := f.h.CreateReview(userCtx("buyer-1"), &engagementv1.CreateReviewRequest{ListingId: "l-1", OrderId: "o-1", Rating: 5})
		return err
	}
	assertRefused(t, create(), codes.FailedPrecondition, "REVIEW_NOT_ELIGIBLE", nil)

	rev := f.seed(t, "l-1", "seller-1", 5, true)
	reply := func(body string) error {
		_, err := f.h.ReplyToReview(userCtx("seller-1"), &engagementv1.ReplyToReviewRequest{ReviewId: rev.ID, Body: body})
		return err
	}
	assertRefused(t, reply(strings.Repeat("é", 501)), codes.InvalidArgument, "REPLY_TOO_LONG", map[string]string{"limit": "500"})
	if err := reply("cảm ơn bạn"); err != nil {
		t.Fatal(err)
	}
	assertRefused(t, reply("cảm ơn bạn"), codes.AlreadyExists, "REVIEW_REPLY_EXISTS", nil)

	esc := newEscFixture(t)
	closed := esc.seed(t, store.Dispute{ReturnID: "r-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Status: store.DisputeStatusRejected})
	_, err := esc.h.ResolveDispute(adminCtx(), &engagementv1.ResolveDisputeRequest{DisputeId: closed, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING})
	assertRefused(t, err, codes.FailedPrecondition, "DISPUTE_CLOSED", nil)
	open := esc.seed(t, store.Dispute{ReturnID: "r-2", ClaimantID: "buyer-1", DefendantID: "seller-1"})
	_, err = esc.h.ResolveDispute(adminCtx(), &engagementv1.ResolveDisputeRequest{
		DisputeId: open, Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED, Ruling: rulingSeller,
	})
	assertRefused(t, err, codes.FailedPrecondition, "DISPUTE_TRANSITION_NOT_ALLOWED", nil)
}

func TestAReportOfOtherNeedsANote(t *testing.T) {
	h := newHandler(t, deps{})
	report := func(note string) error {
		_, err := h.CreateReport(userCtx("u-1"), &engagementv1.CreateReportRequest{
			TargetType: engagementv1.ReportTargetType_REPORT_TARGET_TYPE_LISTING,
			TargetId:   "0f8fad5b-d9cb-469f-a165-70867728950e",
			Reason:     listingv1.ModerationReason_MODERATION_REASON_OTHER, Note: note,
		})
		return err
	}
	assertRefused(t, report("  "), codes.InvalidArgument, "REPORT_NOTE_REQUIRED", nil)
	assertRefused(t, report(strings.Repeat("é", 501)), codes.InvalidArgument, "REPORT_NOTE_TOO_LONG", map[string]string{"limit": "500"})
	if err := report("hàng không đúng"); err != nil {
		t.Fatal(err)
	}
}
