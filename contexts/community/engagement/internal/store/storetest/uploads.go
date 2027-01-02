package storetest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

type FakeUploadRepository struct {
	mu       sync.Mutex
	uploads  map[string]store.Upload
	Erased   struct{ Evidence, Review []string }
	Attached map[string]bool
	Reviews  *FakeReviewRepository
}

func NewFakeUploadRepository() *FakeUploadRepository {
	return &FakeUploadRepository{uploads: map[string]store.Upload{}}
}

func (f *FakeUploadRepository) CreateUpload(_ context.Context, u store.Upload, limit int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	open := 0
	for _, have := range f.uploads {
		if have.UserID == u.UserID {
			open++
		}
	}
	if open >= limit {
		return store.ErrUploadLimit
	}
	f.uploads[u.Key] = u
	return nil
}

func (f *FakeUploadRepository) Uploads(_ context.Context, userID, purpose string, keys []string) (map[string]store.Upload, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]store.Upload{}
	for _, key := range keys {
		if u, ok := f.uploads[key]; ok && u.UserID == userID && u.Purpose == purpose {
			out[key] = u
		}
	}
	return out, nil
}

func (f *FakeUploadRepository) PicturesToErase(context.Context, string) ([]string, []string, error) {
	return f.Erased.Evidence, f.Erased.Review, nil
}

func (f *FakeUploadRepository) ExpiredUploads(_ context.Context, before time.Time, afterKey string, limit int) ([]store.ExpiredUpload, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.ExpiredUpload
	for key, u := range f.uploads {
		if u.ExpiresAt.Before(before) && key > afterKey {
			up := store.ExpiredUpload{Key: key, Purpose: u.Purpose, Attached: f.Attached[key]}
			f.describeHolders(&up)
			out = append(out, up)
		}
	}
	slices.SortFunc(out, func(a, b store.ExpiredUpload) int { return strings.Compare(a.Key, b.Key) })
	return out[:min(limit, len(out))], nil
}

func (f *FakeUploadRepository) DeleteUpload(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.uploads, key)
	return nil
}

func (f *FakeUploadRepository) describeHolders(up *store.ExpiredUpload) {
	if f.Reviews == nil {
		return
	}
	holders := f.Reviews.matching(func(rev store.Review) bool { return slices.Contains(rev.MediaURLs, up.Key) })
	if len(holders) == 0 {
		return
	}
	up.Unsettled = slices.ContainsFunc(holders, unsettled)
	if !slices.ContainsFunc(holders, func(rev store.Review) bool { return rev.PictureLocation != store.PicturesPrivate }) {
		up.PrivateReview = holders[0].ID
	}
}

func (f *FakeUploadRepository) WithReviewPictures(
	_ context.Context, reviewID string, move func(store.ReviewPictures, func(string) error) error,
) error {
	if f.Reviews == nil {
		return nil
	}
	p, ok := f.Reviews.reviewPictures(reviewID)
	if !ok {
		return nil
	}
	return move(p, func(location string) error {
		f.Reviews.setPictureLocation(reviewID, location)
		return nil
	})
}

func (f *FakeUploadRepository) UnsettledReviewPictures(_ context.Context, afterID string, limit int) ([]string, error) {
	if f.Reviews == nil {
		return nil, nil
	}
	var out []string
	for _, rev := range f.Reviews.matching(func(rev store.Review) bool {
		return len(rev.MediaURLs) > 0 && rev.ID > afterID && unsettled(rev)
	}) {
		out = append(out, rev.ID)
	}
	slices.Sort(out)
	return out[:min(limit, len(out))], nil
}
