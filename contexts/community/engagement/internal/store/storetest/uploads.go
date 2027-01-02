package storetest

import (
	"context"
	"sync"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

type FakeUploadRepository struct {
	mu      sync.Mutex
	uploads map[string]store.Upload
	Erased  struct{ Evidence, Review []string }
}

func NewFakeUploadRepository() *FakeUploadRepository {
	return &FakeUploadRepository{uploads: map[string]store.Upload{}}
}

func (f *FakeUploadRepository) CreateUpload(_ context.Context, u store.Upload, limit int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	open := 0
	for _, have := range f.uploads {
		if have.UserID == u.UserID && have.ExpiresAt.After(u.CreatedAt) {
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
