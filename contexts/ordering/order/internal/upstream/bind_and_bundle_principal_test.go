package upstream

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	sdkauth "github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type bindingVoucher struct{ fakeVoucher }

func (f bindingVoucher) BindReservation(ctx context.Context, _ *promotionv1.BindReservationRequest) (*promotionv1.BindReservationResponse, error) {
	f.rec(ctx, "BindReservation")
	return &promotionv1.BindReservationResponse{}, nil
}

type bundleListing struct{ fakeListing }

func (f bundleListing) GetBundle(ctx context.Context, _ *listingv1.GetBundleRequest) (*listingv1.GetBundleResponse, error) {
	f.rec(ctx, "GetBundle")
	return &listingv1.GetBundleResponse{}, nil
}

func wireBindAndBundle(t *testing.T) *wired {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &seenMD{seen: map[string]metadata.MD{}}
	srv := grpc.NewServer()
	listingv1.RegisterListingServiceServer(srv, bundleListing{fakeListing{seenMD: s}})
	promotionv1.RegisterVoucherServiceServer(srv, bindingVoucher{fakeVoucher{seenMD: s}})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := sdkupstream.NewClient(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &wired{
		seen:    s,
		stock:   NewServiceStockClient(listingv1.NewListingServiceClient(conn)),
		voucher: NewServicePromotionClient(promotionv1.NewVoucherServiceClient(conn)),
	}
}

func TestVoucherBindIsSentAsTheOrderService(t *testing.T) {
	w := wireBindAndBundle(t)
	if _, err := w.voucher.BindReservation(buyerCtx(), &promotionv1.BindReservationRequest{}); err != nil {
		t.Fatal(err)
	}
	md := w.seen.get("BindReservation")
	assertPrincipal(t, "BindReservation", md, "service-order", "service", "promotion.reserve")
	if v := md.Get("authorization"); len(v) != 0 {
		t.Errorf("the buyer's authorization reached promotion %d times, want 0", len(v))
	}
}

func TestBundleReadForwardsTheBuyerOrFallsBackToTheService(t *testing.T) {
	anonymous := sdkauth.WithPrincipal(context.Background(), sdkauth.Principal{Type: sdkauth.TypeAnonymous})
	for _, tc := range []struct {
		name            string
		ctx             context.Context
		id, typ, scopes string
	}{
		{"a buyer is forwarded unchanged", buyerCtx(), "u-7", "user", "listing.read"},
		{"no principal reads as the service", context.Background(), "service-order", "service", "listing.read"},
		{"an anonymous caller reads as the service", anonymous, "service-order", "service", "listing.read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := wireBindAndBundle(t)
			bundles, ok := w.stock.(BundleClient)
			if !ok {
				t.Fatal("the wrapped listing client has no bundle read")
			}
			if _, err := bundles.GetBundle(tc.ctx, &listingv1.GetBundleRequest{}); err != nil {
				t.Fatal(err)
			}
			assertPrincipal(t, "GetBundle", w.seen.get("GetBundle"), tc.id, tc.typ, tc.scopes)
		})
	}
}

type stockOnlyClient struct{ DomainClient }

func TestBundleReadWithoutInnerSupportIsUnimplemented(t *testing.T) {
	bundles := NewServiceStockClient(stockOnlyClient{}).(BundleClient)
	if _, err := bundles.GetBundle(context.Background(), &listingv1.GetBundleRequest{}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("err = %v, want Unimplemented", err)
	}
}
