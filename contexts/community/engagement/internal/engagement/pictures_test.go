package engagement_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

type pictureWorld struct {
	repo     *storetest.FakeUploadRepository
	review   *objects.Fake
	evidence *objects.Fake
	hidden   *objects.Fake
	pictures *engagement.Pictures
}

func newPictureWorld() pictureWorld {
	w := pictureWorld{repo: storetest.NewFakeUploadRepository(), review: objects.NewFake("review-pictures"), evidence: objects.NewFake("dispute-evidence"), hidden: objects.NewFake("hidden-pictures")}
	w.pictures = engagement.NewPictures(w.repo, w.review, w.evidence, w.hidden)
	return w
}

const (
	reviewPurpose   = engagementv1.PicturePurpose_PICTURE_PURPOSE_REVIEW
	evidencePurpose = engagementv1.PicturePurpose_PICTURE_PURPOSE_DISPUTE_EVIDENCE
)

func TestAPictureUploadIsSignedIntoTheBucketOfItsPurpose(t *testing.T) {
	w := newPictureWorld()
	for _, tc := range []struct {
		purpose engagementv1.PicturePurpose
		ctype   string
		bucket  string
		ext     string
	}{
		{reviewPurpose, "image/jpeg", "review-pictures", ".jpg"},
		{reviewPurpose, "image/png", "review-pictures", ".png"},
		{evidencePurpose, "image/webp", "dispute-evidence", ".webp"},
	} {
		up, err := w.pictures.CreateUpload(context.Background(), "buyer-1", tc.purpose, tc.ctype, engagement.MaxPictureBytes)
		if err != nil {
			t.Fatalf("%s: %v", tc.ctype, err)
		}
		if !strings.HasSuffix(up.Key, tc.ext) || strings.Contains(up.Key, "buyer-1") {
			t.Errorf("key = %q", up.Key)
		}
		if !strings.Contains(up.URL, "/"+tc.bucket+"/"+up.Key) || up.ExpiresAt.IsZero() {
			t.Errorf("url = %q, expires %v", up.URL, up.ExpiresAt)
		}
	}
}

func TestAPictureUploadIsRefusedForTypeSizePurposeAndCap(t *testing.T) {
	w := newPictureWorld()
	ctx := context.Background()
	for _, tc := range []struct {
		purpose engagementv1.PicturePurpose
		ctype   string
		size    int64
		want    error
	}{
		{engagementv1.PicturePurpose_PICTURE_PURPOSE_UNSPECIFIED, "image/png", 1, engagement.ErrPicturePurpose},
		{reviewPurpose, "image/gif", 1, engagement.ErrPictureType},
		{reviewPurpose, "image/png", 0, engagement.ErrPictureSize},
		{reviewPurpose, "image/png", engagement.MaxPictureBytes + 1, engagement.ErrPictureSize},
	} {
		if _, err := w.pictures.CreateUpload(ctx, "buyer-1", tc.purpose, tc.ctype, tc.size); !errors.Is(err, tc.want) {
			t.Errorf("%v %s %d: %v, want %v", tc.purpose, tc.ctype, tc.size, err, tc.want)
		}
	}
	for range engagement.MaxOpenPictureUploads {
		if _, err := w.pictures.CreateUpload(ctx, "buyer-1", reviewPurpose, "image/png", 10); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pictures.CreateUpload(ctx, "buyer-1", reviewPurpose, "image/png", 10); !errors.Is(err, store.ErrUploadLimit) {
		t.Errorf("past the cap: %v", err)
	}
	if _, err := w.pictures.CreateUpload(ctx, "buyer-2", reviewPurpose, "image/png", 10); err != nil {
		t.Errorf("another user: %v", err)
	}
}

func TestAKeyIsAcceptedOnlyFromItsOwnerForItsPurposeOnceTheObjectIsThere(t *testing.T) {
	w := newPictureWorld()
	ctx := context.Background()
	up, err := w.pictures.CreateUpload(ctx, "buyer-1", reviewPurpose, "image/png", 10)
	if err != nil {
		t.Fatal(err)
	}
	check := func(user, purpose string) error { return w.pictures.Check(ctx, user, purpose, []string{up.Key}) }

	if err := check("buyer-1", store.UploadPurposeReview); !errors.Is(err, engagement.ErrPictureNotUploaded) {
		t.Errorf("no object: %v", err)
	}
	for _, wrong := range []struct {
		ctype string
		size  int64
	}{{"image/jpeg", 10}, {"image/png", 11}} {
		w.review.Put(up.Key, wrong.ctype, wrong.size)
		if err := check("buyer-1", store.UploadPurposeReview); !errors.Is(err, engagement.ErrPictureObjectMismatch) {
			t.Errorf("%v: %v", wrong, err)
		}
		if w.review.Has(up.Key) {
			t.Errorf("%v: the wrong object is kept", wrong)
		}
	}
	w.review.Put(up.Key, "image/png", 10)
	if err := check("buyer-2", store.UploadPurposeReview); !errors.Is(err, engagement.ErrPictureNotYours) {
		t.Errorf("another user: %v", err)
	}
	if err := check("buyer-1", store.UploadPurposeEvidence); !errors.Is(err, engagement.ErrPictureNotYours) {
		t.Errorf("another purpose: %v", err)
	}
	if err := check("buyer-1", store.UploadPurposeReview); err != nil {
		t.Errorf("the owner: %v", err)
	}
	var none *engagement.Pictures
	if err := none.Check(ctx, "buyer-1", store.UploadPurposeReview, []string{up.Key}); !errors.Is(err, engagement.ErrPictureNotYours) {
		t.Errorf("without uploads: %v", err)
	}
	if err := none.Check(ctx, "buyer-1", store.UploadPurposeReview, nil); err != nil {
		t.Errorf("no pictures: %v", err)
	}
}

type recordingEraser struct{ users []string }

func (r *recordingEraser) Erase(_ context.Context, userID string) (int64, error) {
	r.users = append(r.users, userID)
	return 1, nil
}

func TestErasingAnAccountDeletesItsObjectsBeforeItsKeys(t *testing.T) {
	w := newPictureWorld()
	w.repo.Erased.Evidence, w.repo.Erased.Review = []string{"e.jpg"}, []string{"orphan.jpg"}
	w.evidence.Put("e.jpg", "image/jpeg", 1)
	w.review.Put("orphan.jpg", "image/jpeg", 1)
	w.review.Put("kept.jpg", "image/jpeg", 1)
	rows := &recordingEraser{}
	eraser := w.pictures.Eraser(rows)

	w.evidence.SetError(errors.New("storage down"))
	if _, err := eraser.Erase(context.Background(), "buyer-1"); err == nil || len(rows.users) != 0 {
		t.Fatalf("storage down: err %v, rows erased %v", err, rows.users)
	}
	w.evidence.SetError(nil)
	if _, err := eraser.Erase(context.Background(), "buyer-1"); err != nil {
		t.Fatal(err)
	}
	if w.evidence.Has("e.jpg") || w.review.Has("orphan.jpg") || !w.review.Has("kept.jpg") || len(rows.users) != 1 {
		t.Errorf("evidence %v orphan %v kept %v rows %v", w.evidence.Has("e.jpg"), w.review.Has("orphan.jpg"), w.review.Has("kept.jpg"), rows.users)
	}
}

func TestTheSweepRemovesExpiredUploadsAndKeepsAttachedPictures(t *testing.T) {
	w := newPictureWorld()
	ctx := context.Background()
	add := func(purpose string) string {
		t.Helper()
		p := reviewPurpose
		if purpose == store.UploadPurposeEvidence {
			p = evidencePurpose
		}
		up, err := w.pictures.CreateUpload(ctx, "buyer-1", p, "image/png", 10)
		if err != nil {
			t.Fatal(err)
		}
		w.review.Put(up.Key, "image/png", 10)
		w.evidence.Put(up.Key, "image/png", 10)
		return up.Key
	}
	unused, evidence, attached := add(store.UploadPurposeReview), add(store.UploadPurposeEvidence), add(store.UploadPurposeReview)
	w.repo.Attached = map[string]bool{attached: true}
	due := time.Now().Add(engagement.PictureUploadTTL + engagement.PictureSweepAfter + time.Minute)

	if n, err := w.pictures.Sweep(ctx, time.Now().Add(engagement.PictureUploadTTL+engagement.PictureAttachWindow)); err != nil || n != 0 {
		t.Fatalf("a key that a form can still send: swept %d, %v", n, err)
	}
	w.evidence.SetError(errors.New("storage down"))
	if n, err := w.pictures.Sweep(ctx, due); err == nil || n != 2 {
		t.Fatalf("storage down: swept %d, %v", n, err)
	}
	w.evidence.SetError(nil)
	if n, err := w.pictures.Sweep(ctx, due); err != nil || n != 1 {
		t.Fatalf("retry: swept %d, %v", n, err)
	}
	if w.review.Has(unused) || w.evidence.Has(evidence) || !w.review.Has(attached) {
		t.Errorf("unused %v evidence %v attached %v", w.review.Has(unused), w.evidence.Has(evidence), w.review.Has(attached))
	}
	if n, err := w.pictures.Sweep(ctx, due); err != nil || n != 0 {
		t.Errorf("again: swept %d, %v", n, err)
	}
}

func TestAKeyThatNoFormAttachedInTimeIsRefused(t *testing.T) {
	w := newPictureWorld()
	ctx := context.Background()
	add := func(key string, expired time.Duration) {
		t.Helper()
		if err := w.repo.CreateUpload(ctx, store.Upload{
			Key: key, UserID: "buyer-1", Purpose: store.UploadPurposeReview, ContentType: "image/png", Size: 10,
			ExpiresAt: time.Now().Add(-expired),
		}, 100); err != nil {
			t.Fatal(err)
		}
		w.review.Put(key, "image/png", 10)
	}
	add("slow.png", engagement.PictureAttachWindow-time.Minute)
	add("late.png", engagement.PictureAttachWindow+time.Minute)
	if err := w.pictures.Check(ctx, "buyer-1", store.UploadPurposeReview, []string{"slow.png"}); err != nil {
		t.Errorf("inside the window: %v", err)
	}
	if err := w.pictures.Check(ctx, "buyer-1", store.UploadPurposeReview, []string{"late.png"}); !errors.Is(err, engagement.ErrPictureNotUploaded) {
		t.Errorf("past the window: %v", err)
	}
}

func uploaded(t *testing.T, user, purpose, key string) *engagement.Pictures {
	t.Helper()
	w := newPictureWorld()
	if err := w.repo.CreateUpload(context.Background(), store.Upload{
		Key: key, UserID: user, Purpose: purpose, ContentType: "image/jpeg", Size: 10, ExpiresAt: time.Now().Add(time.Minute),
	}, 100); err != nil {
		t.Fatal(err)
	}
	w.review.Put(key, "image/jpeg", 10)
	w.evidence.Put(key, "image/jpeg", 10)
	return w.pictures
}
