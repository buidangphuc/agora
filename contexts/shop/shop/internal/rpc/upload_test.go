package rpc_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestTheUploadLinkHasLimits(t *testing.T) {
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	ask := func(contentType string, size int64) (*shopv1.GetShopImageUploadUrlResponse, error) {
		return e.h.GetShopImageUploadUrl(seller("seller-1"), &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: contentType, SizeBytes: size})
	}
	for name, c := range map[string]struct {
		contentType string
		size        int64
	}{"svg": {"image/svg+xml", 10}, "empty": {"image/png", 0}, "too large": {"image/png", 10<<20 + 1}} {
		_, err := ask(c.contentType, c.size)
		t.Run(name, func(t *testing.T) { wantCode(t, err, codes.InvalidArgument) })
	}
	for contentType, ext := range map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"} {
		res, err := ask(contentType, 10<<20)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(res.GetImageKey(), id+"/") || !strings.HasSuffix(res.GetImageKey(), ext) || !strings.Contains(res.GetUploadUrl(), "X-Amz-Expires=900") {
			t.Errorf("answer = %v", res)
		}
		if left := time.Until(res.GetExpiresAt().AsTime()); left < 14*time.Minute || left > 15*time.Minute {
			t.Errorf("expires in %v", left)
		}
	}
}

func TestAnErasedOwnerGetsNoUploadLink(t *testing.T) {
	// scenario: Shop erasure: An upload link while the erasure runs
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	ask := func() error {
		_, err := e.h.GetShopImageUploadUrl(seller("seller-1"), &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: "image/png", SizeBytes: 10})
		return err
	}
	hash := sha256.Sum256([]byte("seller-1"))
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO erased_owners (owner_hash, erased_at) VALUES ($1, now())`, hex.EncodeToString(hash[:])); err != nil {
		t.Fatal(err)
	}
	wantCode(t, ask(), codes.PermissionDenied)
	if err := e.store.Erase(context.Background(), "evt-1", "seller-1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, ask(), codes.NotFound)
}
