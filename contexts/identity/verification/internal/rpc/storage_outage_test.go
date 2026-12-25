package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
)

var errStorageDown = errors.New("storage down")

type partlyDownStore struct {
	*objects.Fake
	statDownFor string
	deleteDown  bool
}

func (s *partlyDownStore) Stat(ctx context.Context, key string) (objects.Info, error) {
	if key == s.statDownFor {
		return objects.Info{}, errStorageDown
	}
	return s.Fake.Stat(ctx, key)
}

func (s *partlyDownStore) Delete(ctx context.Context, key string) error {
	if s.deleteDown {
		return errStorageDown
	}
	return s.Fake.Delete(ctx, key)
}

func (e *kycEnv) serveWith(repo store.KycRepository, objs objects.Store) {
	e.t.Helper()
	svc := verification.NewVerificationService(repo, verification.WithObjects(objs), verification.WithClock(e.clk.Now))
	h, err := rpc.NewHandler(svc, e.audit, quiet())
	if err != nil {
		e.t.Fatalf("NewHandler: %v", err)
	}
	e.h = h
}

func wantInternal(t *testing.T, err error) {
	t.Helper()
	wantCode(t, err, codes.Internal)
	wantMessage(t, err, "internal error")
}

func TestStorageOutageDuringSubmitIsInternalAndTheSameDocumentsSubmitLater(t *testing.T) {
	e := newKyc(t)
	seller := buyer("seller_1")
	ref := e.upload(seller)

	e.objs.SetError(errStorageDown)
	_, err := e.submitRefs(seller, ref)
	wantInternal(t, err)
	e.assertNoSubmission("seller_1")
	if !e.objs.Has(ref) {
		t.Fatal("the outage removed the uploaded document")
	}

	e.objs.SetError(nil)
	r, err := e.submitRefs(seller, ref)
	if err != nil || r.GetStatus() != stPending {
		t.Fatalf("submit after recovery = %v, %v; want PENDING", r, err)
	}
}

func TestOutageOnTheSecondDocumentKeepsTheFirstGrantUsable(t *testing.T) {
	e := newKyc(t)
	objs := &partlyDownStore{Fake: e.objs}
	e.serveWith(storetest.NewInMemoryKycRepo(), objs)
	seller := buyer("seller_1")
	first, second := e.upload(seller), e.upload(seller)

	objs.statDownFor = second
	_, err := e.submitRefs(seller, first, second)
	wantInternal(t, err)
	e.assertNoSubmission("seller_1")
	if _, err := e.submitRefs(seller, first); err != nil {
		t.Fatalf("the first grant is no longer usable: %v", err)
	}
}

func TestMismatchingDocumentThatCannotBeRemovedIsInternal(t *testing.T) {
	e := newKyc(t)
	e.serveWith(storetest.NewInMemoryKycRepo(), &partlyDownStore{Fake: e.objs, deleteDown: true})
	seller := buyer("seller_1")
	ref := e.grant(seller)
	e.objs.Put(ref, jpeg, 2048)

	_, err := e.submitRefs(seller, ref)
	wantInternal(t, err)
	e.assertNoSubmission("seller_1")
}

func TestFailedUploadURLsUseNoQuota(t *testing.T) {
	e := newKyc(t)
	seller := buyer("seller_1")
	e.objs.SetError(errStorageDown)
	for range 10 {
		r, err := e.grantReq(seller, jpeg, 1024)
		wantInternal(t, err)
		if r != nil {
			t.Fatalf("response during the outage = %v, want none", r)
		}
	}
	e.objs.SetError(nil)
	for range 10 {
		e.grant(seller)
	}
	_, err := e.grantReq(seller, jpeg, 1024)
	wantCode(t, err, codes.ResourceExhausted)
}

func TestFailedDocumentURLReturnsNoURLAndOneAuditEvent(t *testing.T) {
	e := newKyc(t)
	id, _ := e.submit(buyer("seller_1"), 1)
	e.objs.SetError(errStorageDown)
	r, err := e.docURL(admin("adm"), id, 0)
	wantInternal(t, err)
	if r != nil {
		t.Fatalf("response during the outage = %v, want none", r)
	}
	if n := e.audit.count(); n != 1 {
		t.Fatalf("audit events = %d, want 1", n)
	}
}
