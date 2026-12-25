package rpc_test

import (
	"testing"
	"time"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

func TestQueueRowCarriesTheSubmissionAndItsReview(t *testing.T) {
	e := newKyc(t)
	createdAt := e.clk.Now()
	pending, _ := e.submit(buyer("seller_1"), 1)
	rejected, _ := e.submit(buyer("seller_2"), 1)
	approved, _ := e.submit(buyer("seller_3"), 1)
	e.clk.advance(time.Hour)
	reviewedAt := e.clk.Now()
	if err := e.review(admin("adm"), rejected, "reject", verificationv1.KycRejectReason_KYC_REJECT_REASON_DOCUMENT_EXPIRED); err != nil {
		t.Fatal(err)
	}
	if err := e.review(admin("adm"), approved, "approve", 0); err != nil {
		t.Fatal(err)
	}

	l, err := e.list(admin("adm"), stUnspecified, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.GetPage().GetTotal(); got != -1 {
		t.Errorf("total = %d, want -1", got)
	}
	rows := map[string]*verificationv1.KycSubmission{}
	for _, row := range l.GetSubmissions() {
		rows[row.GetId()] = row
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %v, want 3", l.GetSubmissions())
	}
	for name, want := range map[string]struct {
		id, user string
		reason   verificationv1.KycRejectReason
		status   verificationv1.VerificationStatus
	}{
		"pending":  {pending, "seller_1", 0, stPending},
		"rejected": {rejected, "seller_2", verificationv1.KycRejectReason_KYC_REJECT_REASON_DOCUMENT_EXPIRED, stRejected},
		"approved": {approved, "seller_3", 0, stVerified},
	} {
		row := rows[want.id]
		if row.GetUserId() != want.user || row.GetDocumentType() != verificationv1.KycDocumentType_KYC_DOCUMENT_TYPE_NATIONAL_ID || row.GetRejectReason() != want.reason || row.GetStatus() != want.status {
			t.Errorf("%s: row = %v", name, row)
		}
		if !row.GetCreatedAt().AsTime().Equal(createdAt) {
			t.Errorf("%s: created_at = %v, want %v", name, row.GetCreatedAt().AsTime(), createdAt)
		}
		if reviewed := row.GetReviewedAt() != nil; reviewed != (name != "pending") {
			t.Errorf("%s: reviewed_at = %v", name, row.GetReviewedAt())
		}
	}
	if got := rows[rejected].GetReviewedAt().AsTime(); !got.Equal(reviewedAt) {
		t.Errorf("rejected: reviewed_at = %v, want %v", got, reviewedAt)
	}
}
