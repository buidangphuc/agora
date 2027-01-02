package rpc_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

func wantCause(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	var got []*errdetails.ErrorInfo
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			got = append(got, info)
		}
	}
	if status.Code(err) != code || len(got) != 1 || got[0].GetDomain() != "verification" || got[0].GetReason() != reason || !maps.Equal(got[0].GetMetadata(), metadata) {
		t.Errorf("err = %v with %v, want %v %s %v", err, got, code, reason, metadata)
	}
}

func TestUploadRefusalsNameTheirCause(t *testing.T) {
	e := newKyc(t)
	ctx := buyer("u-1")
	_, err := e.grantReq(ctx, "text/plain", 10)
	wantCause(t, err, codes.InvalidArgument, "UPLOAD_TYPE_INVALID", nil)
	_, err = e.grantReq(ctx, jpeg, 5242881)
	wantCause(t, err, codes.InvalidArgument, "UPLOAD_SIZE_INVALID", map[string]string{"limit": "5242880"})

	_, err = e.submitRefs(ctx, e.grant(ctx))
	wantCause(t, err, codes.FailedPrecondition, "DOCUMENT_NOT_UPLOADED", nil)
	wrong := e.grant(ctx)
	e.objs.Put(wrong, jpeg, 9)
	_, err = e.submitRefs(ctx, wrong)
	wantCause(t, err, codes.FailedPrecondition, "DOCUMENT_MISMATCH", nil)
	_, err = e.submitRefs(ctx, "kyc/u-1/00000000-0000-0000-0000-000000000000")
	wantCause(t, err, codes.InvalidArgument, "UPLOAD_GRANT_INVALID", nil)
	ref := e.upload(ctx)
	_, err = e.submitRefs(ctx, ref, ref, ref, ref)
	wantCause(t, err, codes.InvalidArgument, "DOCUMENT_LIMIT", map[string]string{"limit": "3"})
	e.clk.advance(time.Hour)
	_, err = e.submitRefs(ctx, ref)
	wantCause(t, err, codes.FailedPrecondition, "UPLOAD_GRANT_EXPIRED", nil)

	other := buyer("u-2")
	for range 10 {
		e.grant(other)
	}
	_, err = e.grantReq(other, jpeg, 10)
	wantCause(t, err, codes.ResourceExhausted, "UPLOAD_GRANT_LIMIT", map[string]string{"limit": "10"})
}

func TestReviewRefusalsNameTheirCause(t *testing.T) {
	h := newHandler()
	id := submit(admin("admin_1"), t, h)
	approve := func(ctx context.Context) error {
		_, err := h.ReviewKyc(ctx, &verificationv1.ReviewKycRequest{Id: id, ReviewDecision: verificationv1.KycDecision_KYC_DECISION_APPROVE})
		return err
	}
	wantCause(t, approve(admin("admin_1")), codes.PermissionDenied, "OWN_SUBMISSION", nil)
	if err := approve(admin("admin_2")); err != nil {
		t.Fatalf("review: %v", err)
	}
	wantCause(t, approve(admin("admin_2")), codes.FailedPrecondition, "SUBMISSION_ALREADY_REVIEWED", nil)
}
