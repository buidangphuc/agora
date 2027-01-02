package objects

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Fake struct {
	Bucket string

	mu   sync.Mutex
	objs map[string]Info
	err  error
	ops  map[string]error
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

func (f *Fake) SetOpError(op string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ops == nil {
		f.ops = map[string]error{}
	}
	f.ops[op] = err
}

func (f *Fake) failure(op string) error { return errors.Join(f.err, f.ops[op]) }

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
	if err := f.failure("stat"); err != nil {
		return Info{}, err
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
	if err := f.failure("copy"); err != nil {
		return err
	}
	f.objs[key] = info
	return nil
}

func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failure("delete"); err != nil {
		return err
	}
	delete(f.objs, key)
	return nil
}
