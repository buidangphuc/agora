package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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

	f.verifier.orders["buyer-1|o-2|l-1"] = "seller-1"
	_, err = f.h.CreateReview(userCtx("buyer-1"), &engagementv1.CreateReviewRequest{ListingId: "l-1", OrderId: "o-2", Rating: 5, MediaUrls: []string{pictureKey}})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("a key that another review holds: %v", err)
	}

	private.SetOpError("copy", errors.New("storage down"))
	if _, err := f.hide(adminCtxAs("adm-1"), id, "spam"); err != nil {
		t.Fatalf("a move that fails undid the hide: %v", err)
	}
	if !public.Has(pictureKey) {
		t.Fatal("the only copy is lost")
	}
	if got := hiddenLinks(); len(got) != 0 {
		t.Errorf("a link into the private bucket before the copy is there: %v", got)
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

type silentStore struct{ *objects.Fake }

func (s silentStore) Stat(ctx context.Context, _ string) (objects.Info, error) {
	<-ctx.Done()
	return objects.Info{}, ctx.Err()
}

func TestAStoreThatDoesNotAnswerDoesNotHoldUpAHide(t *testing.T) {
	repo := storetest.NewFakeUploadRepository()
	public := objects.NewFake("review-pictures")
	pictures := engagement.NewPictures(repo, public, objects.NewFake("dispute-evidence"), silentStore{objects.NewFake("hidden-pictures")})
	f := newReviewFixtureWith(t, pictures)
	repo.Reviews = f.repo.FakeReviewRepository
	rev, err := f.repo.CreateReview(t.Context(), store.Review{ListingID: "l-1", UserID: "buyer-1", OrderID: "o-1", Rating: 5, MediaURLs: []string{pictureKey}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(adminCtxAs("adm-1"), 5*time.Second)
	defer cancel()
	start := time.Now()
	if _, err := f.hide(ctx, rev.ID, "spam"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the hide took %s", took)
	}
}
