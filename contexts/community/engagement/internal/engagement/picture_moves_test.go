package engagement_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/config"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

type moveWorld struct {
	pictureWorld
	reviews *storetest.FakeReviewRepository
}

func newMoveWorld() moveWorld {
	w := moveWorld{pictureWorld: newPictureWorld(), reviews: storetest.NewFakeReviewRepository()}
	w.repo.Reviews = w.reviews
	return w
}

func (w moveWorld) post(t *testing.T, order string, keys ...string) string {
	t.Helper()
	rev, err := w.reviews.CreateReview(context.Background(), store.Review{ListingID: "l-1", UserID: "buyer-1", OrderID: order, MediaURLs: keys})
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range keys {
		w.review.Put(key, "image/png", int64(10+i))
	}
	return rev.ID
}

func (w moveWorld) hide(t *testing.T, id string) {
	t.Helper()
	if _, err := w.reviews.HideReview(context.Background(), id, "adm", "OTHER", "x"); err != nil {
		t.Fatal(err)
	}
}

func (w moveWorld) unhide(t *testing.T, id string) {
	t.Helper()
	if _, err := w.reviews.UnhideReview(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func (w moveWorld) location(t *testing.T, id string) string {
	t.Helper()
	rev, err := w.reviews.GetReview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return rev.PictureLocation
}

func (w moveWorld) assertAt(t *testing.T, id, location string, keys ...string) {
	t.Helper()
	if got := w.location(t, id); got != location {
		t.Errorf("location = %s, want %s", got, location)
	}
	public := location == store.PicturesPublic
	for _, key := range keys {
		if w.review.Has(key) != public || w.hidden.Has(key) == public {
			t.Errorf("%s %s: public %v, private %v", location, key, w.review.Has(key), w.hidden.Has(key))
		}
	}
}

func TestHidingAReviewMovesItsPicturesAndShowingMovesThemBack(t *testing.T) {
	w := newMoveWorld()
	ctx := context.Background()
	id := w.post(t, "o-1", "a.png", "b.png")
	w.hide(t, id)
	for range 2 {
		if err := w.pictures.Move(ctx, id); err != nil {
			t.Fatal(err)
		}
		w.assertAt(t, id, store.PicturesPrivate, "a.png", "b.png")
	}
	w.unhide(t, id)
	for range 2 {
		if err := w.pictures.Move(ctx, id); err != nil {
			t.Fatal(err)
		}
		w.assertAt(t, id, store.PicturesPublic, "a.png", "b.png")
	}
}

func TestAMoveThatFailsAtAnyStepKeepsACopyAndIsRepeated(t *testing.T) {
	down := errors.New("storage down")
	for name, tc := range map[string]struct {
		show   bool
		bucket func(moveWorld) *objects.Fake
		op     string
	}{
		"hide: read the private copy": {false, func(w moveWorld) *objects.Fake { return w.hidden }, "stat"},
		"hide: copy":                  {false, func(w moveWorld) *objects.Fake { return w.hidden }, "copy"},
		"hide: delete the public":     {false, func(w moveWorld) *objects.Fake { return w.review }, "delete"},
		"show: copy":                  {true, func(w moveWorld) *objects.Fake { return w.review }, "copy"},
		"show: delete the private":    {true, func(w moveWorld) *objects.Fake { return w.hidden }, "delete"},
	} {
		for _, turnBack := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				w := newMoveWorld()
				ctx := context.Background()
				id := w.post(t, "o-1", "a.png")
				w.hide(t, id)
				if tc.show {
					if err := w.pictures.Move(ctx, id); err != nil {
						t.Fatal(err)
					}
					w.unhide(t, id)
				}
				tc.bucket(w).SetOpError(tc.op, down)
				if err := w.pictures.Move(ctx, id); !errors.Is(err, down) {
					t.Fatalf("move = %v", err)
				}
				if !w.review.Has("a.png") && !w.hidden.Has("a.png") {
					t.Fatal("the only copy is lost")
				}
				tc.bucket(w).SetOpError(tc.op, nil)
				hidden := !tc.show
				if turnBack {
					hidden = tc.show
					if hidden {
						w.hide(t, id)
					} else {
						w.unhide(t, id)
					}
				}
				if _, err := w.pictures.MoveDue(ctx); err != nil {
					t.Fatal(err)
				}
				want := store.PicturesPublic
				if hidden {
					want = store.PicturesPrivate
				}
				w.assertAt(t, id, want, "a.png")
			})
		}
	}
}

func TestAPrivateCopyIsNotOverwrittenByANewUploadUnderItsKey(t *testing.T) {
	w := newMoveWorld()
	ctx := context.Background()
	id := w.post(t, "o-1", "a.png")
	w.hide(t, id)
	w.review.SetOpError("delete", errors.New("down"))
	_ = w.pictures.Move(ctx, id)
	w.review.SetOpError("delete", nil)
	w.review.Put("a.png", "image/png", 999)
	if err := w.pictures.Move(ctx, id); err != nil {
		t.Fatal(err)
	}
	w.unhide(t, id)
	w.review.Put("a.png", "image/png", 999)
	if err := w.pictures.Move(ctx, id); err != nil {
		t.Fatal(err)
	}
	if info, err := w.review.Stat(ctx, "a.png"); err != nil || info.Size != 10 {
		t.Errorf("public object = %+v, %v; want the original", info, err)
	}
}

func TestTheJobMovesEveryReviewWhosePicturesAreElsewhere(t *testing.T) {
	w := newMoveWorld()
	ctx := context.Background()
	hidden, shown, bare := w.post(t, "o-1", "a.png"), w.post(t, "o-2", "b.png"), w.post(t, "o-3")
	w.hide(t, hidden)
	w.hide(t, bare)
	n, err := w.pictures.MoveDue(ctx)
	if err != nil || n != 1 {
		t.Fatalf("moved %d, %v", n, err)
	}
	w.assertAt(t, hidden, store.PicturesPrivate, "a.png")
	w.assertAt(t, shown, store.PicturesPublic, "b.png")
}

func TestTheSweepDeletesANewUploadUnderTheKeyOfAPrivatePicture(t *testing.T) {
	w := newMoveWorld()
	ctx := context.Background()
	up, err := w.pictures.CreateUpload(ctx, "buyer-1", reviewPurpose, "image/png", 10)
	if err != nil {
		t.Fatal(err)
	}
	id := w.post(t, "o-1", up.Key)
	w.repo.Attached = map[string]bool{up.Key: true}
	w.hide(t, id)
	due := time.Now().Add(engagement.PictureUploadTTL + engagement.PictureSweepAfter + time.Minute)

	if n, err := w.pictures.Sweep(ctx, due); err != nil || n != 0 || !w.review.Has(up.Key) {
		t.Fatalf("not moved yet: swept %d, %v, public %v", n, err, w.review.Has(up.Key))
	}
	if err := w.pictures.Move(ctx, id); err != nil {
		t.Fatal(err)
	}
	w.review.Put(up.Key, "image/png", 10)
	if n, err := w.pictures.Sweep(ctx, due); err != nil || n != 1 {
		t.Fatalf("swept %d, %v", n, err)
	}
	if w.review.Has(up.Key) || !w.hidden.Has(up.Key) {
		t.Errorf("public %v private %v", w.review.Has(up.Key), w.hidden.Has(up.Key))
	}
}

func TestErasureDeletesAnUnusedReviewPictureFromBothBuckets(t *testing.T) {
	w := newMoveWorld()
	w.repo.Erased.Review = []string{"orphan.jpg"}
	w.review.Put("orphan.jpg", "image/jpeg", 1)
	w.hidden.Put("orphan.jpg", "image/jpeg", 1)
	rows := &recordingEraser{}
	if _, err := w.pictures.Eraser(rows).Erase(context.Background(), "buyer-1"); err != nil {
		t.Fatal(err)
	}
	if left := []bool{w.review.Has("orphan.jpg"), w.hidden.Has("orphan.jpg")}; slices.Contains(left, true) {
		t.Errorf("left = %v", left)
	}
}

func TestAMissingDestinationBucketKeepsTheOnlyCopy(t *testing.T) {
	for name, show := range map[string]bool{"hide": false, "show": true} {
		t.Run(name, func(t *testing.T) {
			missing, source := "hidden-pictures", "review-pictures"
			if show {
				missing, source = source, missing
			}
			var deleted []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodDelete:
					deleted = append(deleted, r.URL.Path)
					w.WriteHeader(http.StatusNoContent)
				case strings.HasPrefix(r.URL.Path, "/"+missing+"/"):
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte("<Error><Code>NoSuchBucket</Code></Error>"))
				}
			}))
			defer srv.Close()
			bucket := func(name string) objects.Store {
				m, err := objects.NewMinio(config.Storage{Endpoint: srv.URL, AccessKey: "k", SecretKey: "s"}, name)
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			w := newMoveWorld()
			pictures := engagement.NewPictures(w.repo, bucket("review-pictures"), bucket("dispute-evidence"), bucket("hidden-pictures"))
			id := w.post(t, "o-1", "a.png")
			w.hide(t, id)
			if show {
				if err := w.pictures.Move(context.Background(), id); err != nil {
					t.Fatal(err)
				}
				w.unhide(t, id)
			}
			if err := pictures.Move(context.Background(), id); err == nil {
				t.Error("a move into a missing bucket succeeded")
			}
			if len(deleted) != 0 || w.location(t, id) != store.PicturesMoving {
				t.Errorf("source %s: deleted %v, location %s", source, deleted, w.location(t, id))
			}
		})
	}
}
