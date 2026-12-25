package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

func TestReviewKycSucceedsAfterAuditRecovers(t *testing.T) {
	e := newEnv()
	id := submit(buyer("u-1"), t, e.h)
	e.audit.err = status.Error(codes.Unavailable, "audit down")
	_, err := e.review(admin("adm-1"), id, "approve")
	wantCode(t, err, codes.Unavailable)
	e.assertPending(t, id)
	refused := e.audit.count()

	e.audit.err = nil
	rev, err := e.review(admin("adm-1"), id, "approve")
	if err != nil {
		t.Fatalf("ReviewKyc after audit recovered: %v", err)
	}
	if rev.GetStatus() != verificationv1.VerificationStatus_VERIFICATION_STATUS_VERIFIED {
		t.Errorf("status = %v, want VERIFIED", rev.GetStatus())
	}
	accepted := e.audit.events[refused:]
	if len(accepted) != 1 || accepted[0].Action != "kyc.review" || accepted[0].TargetID != id || accepted[0].Metadata["decision"] != "approve" {
		t.Errorf("accepted events = %+v, want one kyc.review of the submission", accepted)
	}
	st, err := e.h.GetVerificationStatus(buyer("u-1"), &verificationv1.GetVerificationStatusRequest{})
	if err != nil || !st.GetBadge() || st.GetStatus() != verificationv1.VerificationStatus_VERIFICATION_STATUS_VERIFIED {
		t.Errorf("owner reads %v, %v, want VERIFIED with a badge", st, err)
	}
}
