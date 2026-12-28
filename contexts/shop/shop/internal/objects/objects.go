package objects

import (
	"context"
	"time"
)

type Store interface {
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, error)
	PublicURL(key string) string
	DeletePrefix(ctx context.Context, prefix string) error
}
