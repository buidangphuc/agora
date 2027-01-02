package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func TestAHiddenReviewMovesItsPicturesAndStaffReadThemThroughSignedLinks(t *testing.T) {
	repo := storetest.NewFakeUploadRepository()
	public, private := objects.NewFake("review-pictures"), objects.NewFake("hidden-pictures")
	pictures := engagement.NewPictures(repo, public, objects.NewFake("dispute-evidence"), private)
	if err := repo.CreateUpload(context.Background(), store.Upload{
		Key: pictureKey, UserID: "buyer-1", Purpose: store.UploadPurposeReview, ContentType: "image/jpeg", Size: 10, ExpiresAt: time.Now().Add(time.Minute),
	}, 100); err != nil {
		t.Fatal(err)
	}
	public.Put(pictureKey, "image/jpeg", 10)
	f := newReviewFixtureWith(t, pictures)
	repo.Reviews = f.repo.FakeReviewRepository
	f.verifier.orders["buyer-1|o-1|l-1"] = "seller-1"
	made, err := f.h.CreateReview(userCtx("buyer-1"), &engagementv1.CreateReviewRequest{ListingId: "l-1", OrderId: "o-1", Rating: 5, MediaUrls: []string{pictureKey}})
	if err != nil {
		t.Fatal(err)
	}
	id := made.GetReview().GetId()
	hiddenLinks := func() []string {
		t.Helper()
		res, err := f.h.ListHiddenReviews(adminCtx(), &engagementv1.ListHiddenReviewsRequest{ListingId: "l-1"})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetReviews()[0].GetReview().GetMediaLinks()
	}
	shownLinks := func() []string {
		t.Helper()
		res, err := f.h.ListReviews(context.Background(), &engagementv1.ListReviewsRequest{ListingId: "l-1"})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetReviews()[0].GetMediaLinks()
	}

	private.SetOpError("copy", errors.New("storage down"))
	if _, err := f.hide(adminCtxAs("adm-1"), id, "spam"); err != nil {
		t.Fatalf("a move that fails undid the hide: %v", err)
	}
	if !public.Has(pictureKey) {
		t.Fatal("the only copy is lost")
	}
	private.SetOpError("copy", nil)
	if _, err := pictures.MoveDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := hiddenLinks(); len(got) != 1 || !strings.HasSuffix(got[0], "/hidden-pictures/"+pictureKey+"?signed=get") {
		t.Errorf("staff links = %v", got)
	}
	if strings.Contains(f.logs.String(), "signed=") {
		t.Error("a signed link is in the log")
	}

	public.SetOpError("copy", errors.New("storage down"))
	if err := f.unhide(adminCtx(), id, "wrong hide"); err != nil {
		t.Fatal(err)
	}
	if got := shownLinks(); len(got) != 0 {
		t.Errorf("a link to a picture that is not public yet: %v", got)
	}
	public.SetOpError("copy", nil)
	if _, err := pictures.MoveDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := shownLinks(); len(got) != 1 || !strings.HasSuffix(got[0], "/review-pictures/"+pictureKey) {
		t.Errorf("public links = %v", got)
	}

	if _, err := f.hide(adminCtxAs("adm-1"), id, "spam"); err != nil {
		t.Fatal(err)
	}
	if public.Has(pictureKey) || !private.Has(pictureKey) {
		t.Errorf("not moved at once: public %v private %v", public.Has(pictureKey), private.Has(pictureKey))
	}
}
