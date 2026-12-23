package upstream_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/upstream"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type fakeListing struct {
	listingv1.UnimplementedListingServiceServer
	mu   sync.Mutex
	md   metadata.MD
	code codes.Code

	images []string
}

func (f *fakeListing) GetListing(ctx context.Context, req *listingv1.GetListingRequest) (*listingv1.GetListingResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.md, _ = metadata.FromIncomingContext(ctx)
	if f.code != codes.OK {
		return nil, status.Error(f.code, "x")
	}
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{
		Id: req.GetId(), SellerId: "seller-9", Title: "Máy ảnh", ImageKeys: f.images,
	}}, nil
}

func reader(t *testing.T, f *fakeListing) *upstream.ListingClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	listingv1.RegisterListingServiceServer(srv, f)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := sdkupstream.NewClient("passthrough:///bufnet", sdkupstream.WithDialOptions(
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() })))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return upstream.NewListingClient(listingv1.NewListingServiceClient(conn))
}

func TestReadListingReturnsSellerTitleFirstImageAndForwardsPrincipal(t *testing.T) {
	f := &fakeListing{images: []string{"first.png", "second.png"}}
	o := reader(t, f)
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "buyer-1", Type: auth.TypeUser})
	want := upstream.Listing{SellerID: "seller-9", Title: "Máy ảnh", ImageKey: "first.png"}
	if got, err := o.ReadListing(ctx, "L1"); err != nil || got != want {
		t.Fatalf("ReadListing = %+v, %v, want %+v", got, err, want)
	}
	if ids := f.md.Get(auth.MDPrincipalID); len(ids) != 1 || ids[0] != "buyer-1" {
		t.Fatalf("principal metadata = %v", f.md)
	}
}

func TestReadListingMapsCodes(t *testing.T) {
	for code, want := range map[codes.Code]error{
		codes.NotFound:    upstream.ErrListingNotFound,
		codes.Unavailable: upstream.ErrDomainUnavailable,
		codes.Internal:    upstream.ErrDomainUnavailable,
	} {
		o := reader(t, &fakeListing{code: code})
		if _, err := o.ReadListing(context.Background(), "L1"); !errors.Is(err, want) {
			t.Errorf("code %v: err = %v, want %v", code, err, want)
		}
	}
}
