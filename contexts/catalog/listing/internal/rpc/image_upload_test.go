package rpc_test

import (
	"net/url"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestGetImageUploadUrl_SizeOutsideTheLimit(t *testing.T) {
	client := startServer(t, storetest.NewInMemoryListingRepository())
	ctx, cancel := principalCtx(t, "listing.read,listing.write")
	defer cancel()
	for _, size := range []int64{-1, 0, 10*1024*1024 + 1} {
		resp, err := client.GetImageUploadUrl(ctx, &listingv1.GetImageUploadUrlRequest{ContentType: "image/png", SizeBytes: size})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("size %d: code = %v (%v), want InvalidArgument", size, status.Code(err), err)
		}
		if resp.GetUploadUrl() != "" {
			t.Errorf("size %d: got an upload url", size)
		}
	}
}

func TestGetImageUploadUrl_SizeInsideTheLimit(t *testing.T) {
	client := startServer(t, storetest.NewInMemoryListingRepository())
	ctx, cancel := principalCtx(t, "listing.read,listing.write")
	defer cancel()
	for _, size := range []int64{1, 10 * 1024 * 1024} {
		resp, err := client.GetImageUploadUrl(ctx, &listingv1.GetImageUploadUrlRequest{ContentType: "image/png", SizeBytes: size})
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		u, err := url.Parse(resp.GetUploadUrl())
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Query().Get("X-Amz-SignedHeaders"); got != "content-length;content-type;host" {
			t.Fatalf("size %d: SignedHeaders = %q, want content-length;content-type;host", size, got)
		}
	}
}
