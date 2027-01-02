package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func uploadedPictures(t *testing.T, user, purpose string, keys ...string) *engagement.Pictures {
	t.Helper()
	repo := storetest.NewFakeUploadRepository()
	review, evidence := objects.NewFake("review-pictures"), objects.NewFake("dispute-evidence")
	bucket := review
	if purpose == store.UploadPurposeEvidence {
		bucket = evidence
	}
	for _, key := range keys {
		if err := repo.CreateUpload(context.Background(), store.Upload{
			Key: key, UserID: user, Purpose: purpose, ContentType: "image/jpeg", Size: 10, ExpiresAt: time.Now().Add(time.Minute),
		}, 100); err != nil {
			t.Fatal(err)
		}
		bucket.Put(key, "image/jpeg", 10)
	}
	return engagement.NewPictures(repo, review, evidence, objects.NewFake("hidden-pictures"))
}

func TestCreatePictureUploadAnswersAnAddressOrSaysWhy(t *testing.T) {
	pictures := uploadedPictures(t, "buyer-1", store.UploadPurposeReview)
	h := newHandler(t, deps{options: []rpc.Option{rpc.WithPictures(pictures)}})
	ask := func(ctx context.Context, ctype string, size int64) (*engagementv1.CreatePictureUploadResponse, error) {
		return h.CreatePictureUpload(ctx, &engagementv1.CreatePictureUploadRequest{
			Purpose: engagementv1.PicturePurpose_PICTURE_PURPOSE_REVIEW, ContentType: ctype, SizeBytes: size,
		})
	}
	_, err := ask(principalCtx("buyer-1", auth.TypeUser, "engagement:read"), "image/png", 1)
	assertRefused(t, err, codes.PermissionDenied, "", nil)
	_, err = ask(userCtx("buyer-1"), "text/html", 1)
	assertRefused(t, err, codes.InvalidArgument, "PICTURE_TYPE_NOT_ALLOWED", nil)
	_, err = ask(userCtx("buyer-1"), "image/png", 5<<20+1)
	assertRefused(t, err, codes.InvalidArgument, "PICTURE_SIZE", map[string]string{"max_bytes": "5242880"})
	for range 30 {
		res, err := ask(userCtx("buyer-1"), "image/png", 10)
		if err != nil {
			t.Fatal(err)
		}
		if res.GetUploadUrl() == "" || res.GetKey() == "" || res.GetExpiresAt() == nil {
			t.Fatalf("response = %v", res)
		}
	}
	_, err = ask(userCtx("buyer-1"), "image/png", 10)
	assertRefused(t, err, codes.ResourceExhausted, "PICTURE_UPLOAD_LIMIT", map[string]string{"limit": "30"})
}

func TestADisputeTakesOnlyTheCallersEvidenceAndHoldsNoMoneyOtherwise(t *testing.T) {
	for name, pictures := range map[string]*engagement.Pictures{
		"another user":    uploadedPictures(t, "buyer-2", store.UploadPurposeEvidence, pictureKey),
		"another purpose": uploadedPictures(t, "buyer-1", store.UploadPurposeReview, pictureKey),
	} {
		t.Run(name, func(t *testing.T) {
			f := newEscFixtureWith(t, pictures)
			_, err := f.h.CreateDispute(userCtx("buyer-1"), &engagementv1.CreateDisputeRequest{
				OrderId: "o-1", ReturnId: "r-1", ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_DAMAGED, EvidenceUrls: []string{pictureKey},
			})
			assertRefused(t, err, codes.InvalidArgument, "PICTURE_NOT_YOURS", nil)
			if len(f.holds.calls) != 0 {
				t.Errorf("money held: %v", f.holds.calls)
			}
		})
	}
}

func TestEvidenceLinksGoToTheClaimantAndStaffAndNeverToTheSeller(t *testing.T) {
	f := newEscFixtureWith(t, uploadedPictures(t, "buyer-1", store.UploadPurposeEvidence, pictureKey))
	id := f.seed(t, store.Dispute{
		ReturnID: "r-1", ClaimantID: "buyer-1", DefendantID: "seller-1", ReasonCode: "DAMAGED",
		EvidenceURLs: []string{pictureKey}, Status: store.DisputeStatusOpen,
	})
	signed := func(d *engagementv1.Dispute) bool {
		return len(d.GetEvidenceLinks()) == 1 && strings.Contains(d.GetEvidenceLinks()[0], "/dispute-evidence/"+pictureKey+"?signed=get")
	}
	for name, ctx := range map[string]context.Context{"claimant": userCtx("buyer-1"), "staff": careMember(staffperm.DisputeView)} {
		got, err := f.h.GetDispute(ctx, &engagementv1.GetDisputeRequest{DisputeId: id})
		if err != nil {
			t.Fatal(err)
		}
		listed, err := f.h.ListOrderDisputes(ctx, &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
		if err != nil {
			t.Fatal(err)
		}
		if !signed(got.GetDispute()) || !signed(listed.GetDisputes()[0]) {
			t.Errorf("%s: links %v and %v", name, got.GetDispute().GetEvidenceLinks(), listed.GetDisputes()[0].GetEvidenceLinks())
		}
	}
	queue, err := f.h.ListDisputes(careMember(staffperm.DisputeView), &engagementv1.ListDisputesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !signed(queue.GetDisputes()[0]) {
		t.Errorf("queue links %v", queue.GetDisputes()[0].GetEvidenceLinks())
	}
	got, err := f.h.GetDispute(userCtx("seller-1"), &engagementv1.GetDisputeRequest{DisputeId: id})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := f.h.ListOrderDisputes(userCtx("seller-1"), &engagementv1.ListOrderDisputesRequest{OrderId: "o-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []*engagementv1.Dispute{got.GetDispute(), listed.GetDisputes()[0]} {
		if len(d.GetEvidenceLinks()) != 0 || len(d.GetEvidenceUrls()) != 0 {
			t.Errorf("seller reads %v %v", d.GetEvidenceLinks(), d.GetEvidenceUrls())
		}
	}
}

func TestAReviewCarriesThePublicAddressOfItsPictures(t *testing.T) {
	f := newReviewFixtureWith(t, uploadedPictures(t, "buyer-1", store.UploadPurposeReview, pictureKey))
	f.verifier.orders["buyer-1|o-1|l-1"] = "seller-1"
	req := &engagementv1.CreateReviewRequest{ListingId: "l-1", OrderId: "o-1", Rating: 5, MediaUrls: []string{pictureKey}}
	made, err := f.h.CreateReview(userCtx("buyer-1"), req)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := f.h.ListReviews(context.Background(), &engagementv1.ListReviewsRequest{ListingId: "l-1"})
	if err != nil {
		t.Fatal(err)
	}
	want := "http://fake-storage/review-pictures/" + pictureKey
	for _, r := range []*engagementv1.Review{made.GetReview(), listed.GetReviews()[0]} {
		if len(r.GetMediaLinks()) != 1 || r.GetMediaLinks()[0] != want {
			t.Errorf("links = %v", r.GetMediaLinks())
		}
	}
	f.verifier.orders["buyer-2|o-2|l-1"] = "seller-1"
	req.OrderId = "o-2"
	_, err = f.h.CreateReview(userCtx("buyer-2"), req)
	assertRefused(t, err, codes.InvalidArgument, "PICTURE_NOT_YOURS", nil)
}
