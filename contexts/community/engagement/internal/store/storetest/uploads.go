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
			out = append(out, store.ExpiredUpload{Key: key, Purpose: u.Purpose, Attached: f.Attached[key]})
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
