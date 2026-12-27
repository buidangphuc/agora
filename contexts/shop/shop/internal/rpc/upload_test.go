package rpc_test

import (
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
