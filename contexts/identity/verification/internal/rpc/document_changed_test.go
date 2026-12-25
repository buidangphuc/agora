package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func wantDocumentChanged(t *testing.T, err error) {
	t.Helper()
	wantCode(t, err, codes.FailedPrecondition)
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() == "DOCUMENT_CHANGED" && info.GetDomain() == "verification" {
			return
		}
	}
	t.Fatalf("details of %v = %v, want reason DOCUMENT_CHANGED of verification", err, status.Convert(err).Details())
}

func (e *kycEnv) reviewEvents() int {
	e.audit.mu.Lock()
	defer e.audit.mu.Unlock()
	n := 0
	for _, ev := range e.audit.events {
		if ev.Action == "kyc.review" {
			n++
		}
	}
	return n
}

func (e *kycEnv) wantPendingWithoutReviewEvent() {
	e.t.Helper()
	if got := e.status(buyer("seller_1"), "").GetStatus(); got != stPending {
		e.t.Fatalf("status = %v, want PENDING", got)
	}
	if n := e.reviewEvents(); n != 0 {
		e.t.Fatalf("kyc.review events = %d, want 0", n)
	}
}

func TestReplacedDocumentCanOnlyBeRejected(t *testing.T) {
	e := newKyc(t)
	id, refs := e.submit(buyer("seller_1"), 1)
	e.objs.Put(refs[0], jpeg, 1024)

	r, err := e.docURL(admin("adm"), id, 0)
	wantDocumentChanged(t, err)
	if r != nil {
		t.Fatalf("response = %v, want no URL", r)
	}
	wantDocumentChanged(t, e.review(admin("adm"), id, "approve", 0))
	e.wantPendingWithoutReviewEvent()

	if err := e.review(admin("adm"), id, "reject", verificationv1.KycRejectReason_KYC_REJECT_REASON_DOCUMENT_MISMATCH); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if got := e.status(buyer("seller_1"), "").GetStatus(); got != stRejected {
		t.Fatalf("status = %v, want REJECTED", got)
	}
}

func TestMissingDocumentCanOnlyBeRejected(t *testing.T) {
	e := newKyc(t)
	id, refs := e.submit(buyer("seller_1"), 1)
	if err := e.objs.Delete(context.Background(), refs[0]); err != nil {
		t.Fatal(err)
	}

	_, err := e.docURL(admin("adm"), id, 0)
	wantDocumentChanged(t, err)
	wantDocumentChanged(t, e.review(admin("adm"), id, "approve", 0))
	e.wantPendingWithoutReviewEvent()
	if err := e.review(admin("adm"), id, "reject", verificationv1.KycRejectReason_KYC_REJECT_REASON_DOCUMENT_UNREADABLE); err != nil {
		t.Fatalf("reject: %v", err)
	}
}

func TestOneReplacedDocumentOfThreeRefusesTheApproval(t *testing.T) {
	e := newKyc(t)
	id, refs := e.submit(buyer("seller_1"), 3)
	e.objs.Put(refs[2], jpeg, 1024)

	for index := range int32(2) {
		if _, err := e.docURL(admin("adm"), id, index); err != nil {
			t.Fatalf("unchanged document %d: %v", index, err)
		}
	}
	_, err := e.docURL(admin("adm"), id, 2)
	wantDocumentChanged(t, err)
	wantDocumentChanged(t, e.review(admin("adm"), id, "approve", 0))
	e.wantPendingWithoutReviewEvent()
}

func TestStorageOutageRefusesTheApprovalAndNotTheRejection(t *testing.T) {
	e := newKyc(t)
	id, _ := e.submit(buyer("seller_1"), 1)
	e.objs.SetError(errStorageDown)

	wantInternal(t, e.review(admin("adm"), id, "approve", 0))
	e.wantPendingWithoutReviewEvent()
	if err := e.review(admin("adm"), id, "reject", verificationv1.KycRejectReason_KYC_REJECT_REASON_DOCUMENT_UNREADABLE); err != nil {
		t.Fatalf("reject during the outage: %v", err)
	}
}

type replacingAudit struct {
	*fakeAudit
	replace func()
}

func (a replacingAudit) WriteAuditEvent(ctx context.Context, ev auditx.Event) error {
	a.replace()
	return a.fakeAudit.WriteAuditEvent(ctx, ev)
}

func TestDocumentReplacedWhileTheAuditIsWrittenIsNotApproved(t *testing.T) {
	e := newKyc(t)
	svc := verification.NewVerificationService(storetest.NewInMemoryKycRepo(), verification.WithObjects(e.objs), verification.WithClock(e.clk.Now))
	var ref string
	h, err := rpc.NewHandler(svc, replacingAudit{e.audit, func() { e.objs.Put(ref, jpeg, 1024) }}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	id, refs := e.submit(buyer("seller_1"), 1)
	ref = refs[0]

	wantDocumentChanged(t, e.review(admin("adm"), id, "approve", 0))
	if got := e.status(buyer("seller_1"), "").GetStatus(); got != stPending {
		t.Fatalf("status = %v, want PENDING", got)
	}
}

type untaggedStore struct{ *objects.Fake }

func (s untaggedStore) Stat(ctx context.Context, key string) (objects.Info, error) {
	info, err := s.Fake.Stat(ctx, key)
	info.ETag = ""
	return info, err
}

func TestDocumentWithoutAnETagIsNotAccepted(t *testing.T) {
	e := newKyc(t)
	e.serveWith(storetest.NewInMemoryKycRepo(), untaggedStore{e.objs})
	ref := e.upload(buyer("seller_1"))

	_, err := e.submitRefs(buyer("seller_1"), ref)
	wantInternal(t, err)
	e.assertNoSubmission("seller_1")
	if !e.objs.Has(ref) {
		t.Fatal("the refused submit removed the document")
	}
}
