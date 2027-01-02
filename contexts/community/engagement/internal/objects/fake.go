package objects

import (
	"context"
	"sync"
	"time"
)

type Fake struct {
	Bucket string

	mu   sync.Mutex
	objs map[string]Info
	err  error
}

func NewFake(bucket string) *Fake { return &Fake{Bucket: bucket, objs: map[string]Info{}} }

func (f *Fake) Put(key, contentType string, size int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[key] = Info{Size: size, ContentType: contentType}
}

func (f *Fake) Has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objs[key]
	return ok
}

func (f *Fake) SetError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *Fake) PresignPut(_ context.Context, key, _ string, _ int64, _ time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return "http://fake-storage/" + f.Bucket + "/" + key + "?signed=put", f.err
}

func (f *Fake) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return "http://fake-storage/" + f.Bucket + "/" + key + "?signed=get", f.err
}

func (f *Fake) PublicURL(key string) string { return "http://fake-storage/" + f.Bucket + "/" + key }

func (f *Fake) Stat(_ context.Context, key string) (Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return Info{}, f.err
	}
	info, ok := f.objs[key]
	if !ok {
		return Info{}, ErrNotFound
	}
	return info, nil
}

func (f *Fake) Name() string { return f.Bucket }

func (f *Fake) Copy(ctx context.Context, from Store, key string) error {
	info, err := from.Stat(ctx, key)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.objs[key] = info
	return nil
}

func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	delete(f.objs, key)
	return nil
}
