package verification_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

func newSvc() *verification.VerificationService {
	return verification.NewVerificationService(storetest.NewInMemoryKycRepo())
}

// Submitting a KYC document creates a PENDING record with no badge yet.
func TestSubmitCreatesPending(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()

	sub, err := svc.Submit(ctx, "user_a", "national_id", "s3://mock/ref-123")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if sub.Status != store.StatusPending {
		t.Fatalf("expected PENDING, got %s", sub.Status)
	}
	if sub.ID == "" {
		t.Fatalf("expected a generated id")
	}

	st, badge, err := svc.GetStatus(ctx, "user_a")
	if err != nil {
		t.Fatalf("get status: %v", err)
	}
	if st != store.StatusPending || badge {
		t.Fatalf("expected PENDING/no-badge, got %s badge=%v", st, badge)
	}
}

// Approving a submission moves it to VERIFIED and earns the badge.
func TestReviewApproveSetsBadge(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()

	sub, err := svc.Submit(ctx, "user_a", "passport", "ref-abc")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	st, err := svc.Review(ctx, sub.ID, verificationv1.KycDecision_KYC_DECISION_APPROVE)
	if err != nil {
		t.Fatalf("review: %v", err)
	}
	if st != store.StatusVerified {
		t.Fatalf("expected VERIFIED, got %s", st)
	}

	got, badge, err := svc.GetStatus(ctx, "user_a")
	if err != nil {
		t.Fatalf("get status: %v", err)
	}
	if got != store.StatusVerified || !badge {
		t.Fatalf("expected VERIFIED/badge=true, got %s badge=%v", got, badge)
	}
}

// Rejecting a submission moves it to REJECTED and grants no badge.
func TestReviewRejectPath(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()

	sub, err := svc.Submit(ctx, "user_b", "business_license", "ref-xyz")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	st, err := svc.Review(ctx, sub.ID, verificationv1.KycDecision_KYC_DECISION_REJECT)
	if err != nil {
		t.Fatalf("review: %v", err)
	}
	if st != store.StatusRejected {
		t.Fatalf("expected REJECTED, got %s", st)
	}

	got, badge, err := svc.GetStatus(ctx, "user_b")
	if err != nil {
		t.Fatalf("get status: %v", err)
	}
	if got != store.StatusRejected || badge {
		t.Fatalf("expected REJECTED/no-badge, got %s badge=%v", got, badge)
	}
}

// A user who never submitted is reported PENDING with no badge, not an error.
func TestGetStatusUnknownUserReturnsPending(t *testing.T) {
	svc := newSvc()
	st, badge, err := svc.GetStatus(context.Background(), "nobody")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st != store.StatusPending || badge {
		t.Fatalf("expected PENDING/no-badge for unknown user, got %s badge=%v", st, badge)
	}
}

// Input validation: empty user, empty fields, bad decision, missing id.
func TestValidation(t *testing.T) {
	svc := newSvc()
	ctx := context.Background()

	if _, err := svc.Submit(ctx, "", "national_id", "ref"); !errors.Is(err, verification.ErrEmptyUser) {
		t.Fatalf("expected ErrEmptyUser, got %v", err)
	}
	if _, err := svc.Submit(ctx, "u", "", "ref"); !errors.Is(err, verification.ErrInvalidDocType) {
		t.Fatalf("expected ErrInvalidDocType, got %v", err)
	}
	if _, err := svc.Submit(ctx, "u", "national_id", "  "); !errors.Is(err, verification.ErrEmptyDocRef) {
		t.Fatalf("expected ErrEmptyDocRef, got %v", err)
	}
	if _, _, err := svc.GetStatus(ctx, ""); !errors.Is(err, verification.ErrEmptyUser) {
		t.Fatalf("expected ErrEmptyUser on GetStatus, got %v", err)
	}
	if _, err := svc.Review(ctx, "", verificationv1.KycDecision_KYC_DECISION_APPROVE); !errors.Is(err, verification.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
	if _, err := svc.Review(ctx, "kyc_x", verificationv1.KycDecision_KYC_DECISION_UNSPECIFIED); !errors.Is(err, verification.ErrInvalidReview) {
		t.Fatalf("expected ErrInvalidReview, got %v", err)
	}
	if _, err := svc.Review(ctx, "kyc_missing", verificationv1.KycDecision_KYC_DECISION_APPROVE); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound reviewing missing id, got %v", err)
	}
}

type sweptRepo struct {
	*storetest.InMemoryKycRepo
	deletedAt time.Time
}

func (r sweptRepo) ListDocuments(_ context.Context, submissionID string) ([]store.Document, error) {
	return []store.Document{{SubmissionID: submissionID, Index: 0, ObjectKey: "kyc/u/k", DeletedAt: &r.deletedAt}}, nil
}

// Scenario: Rejected documents are deleted after 90 days (GetKycDocumentUrl fails NOT_FOUND).
func TestDocumentKeyOfSweptDocumentIsNotFound(t *testing.T) {
	repo := sweptRepo{InMemoryKycRepo: storetest.NewInMemoryKycRepo(), deletedAt: time.Now()}
	sub, err := repo.Create(context.Background(), &store.Submission{ID: "kyc_swept", UserID: "u", DocType: "national_id", DocRef: "kyc/u/k", Status: store.StatusRejected})
	if err != nil {
		t.Fatal(err)
	}
	svc := verification.NewVerificationService(repo)
	if _, _, err := svc.Document(context.Background(), sub.ID, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Document of a swept document: err = %v, want store.ErrNotFound", err)
	}
}

type ttlStore struct {
	*objects.Fake
	ttl *time.Duration
}

func (s ttlStore) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	*s.ttl = ttl
	return s.Fake.PresignGet(ctx, key, ttl)
}

func TestDocumentURLIsSignedForFiveMinutes(t *testing.T) {
	var ttl time.Duration
	objs := objects.NewFake()
	objs.Put("kyc/u/k", "image/jpeg", 10)
	info, err := objs.Stat(context.Background(), "kyc/u/k")
	if err != nil {
		t.Fatal(err)
	}
	svc := verification.NewVerificationService(storetest.NewInMemoryKycRepo(), verification.WithObjects(ttlStore{objs, &ttl}))
	if _, _, err := svc.DocumentURL(context.Background(), store.Document{ObjectKey: "kyc/u/k", ETag: info.ETag}); err != nil {
		t.Fatal(err)
	}
	if ttl != 5*time.Minute {
		t.Fatalf("presigned GET ttl = %s, want 5m", ttl)
	}
}
