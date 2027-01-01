package upstream

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const (
	servicePrincipalID = "service-order"
	stockServiceScope  = "listing.write"
	promotionScope     = "promotion.reserve"
	listingReadScope   = "listing.read"
)

// AsListingReader makes a listing read carry the order service's read authority, whoever asked.
func AsListingReader(ctx context.Context) context.Context {
	return sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, listingReadScope)
}

type Clients struct {
	conns   []*grpc.ClientConn
	Listing DomainClient
	Stock   ReservationReader
	Address identityv1.AddressServiceClient
	Voucher promotionv1.VoucherServiceClient
	Flash   promotionv1.FlashSaleServiceClient
	Xu      promotionv1.XuServiceClient
}

func DialAll(s config.Settings) (*Clients, error) {
	c := &Clients{}
	dial := func(name, addr string) (*grpc.ClientConn, error) {
		conn, err := sdkupstream.NewClient(addr)
		if err != nil {
			c.Close()
			return nil, fmt.Errorf("dial %s %s: %w", name, addr, err)
		}
		c.conns = append(c.conns, conn)
		return conn, nil
	}
	domainConn, err := dial("domain", s.Upstream.DomainAddr)
	if err != nil {
		return nil, err
	}
	identityConn, err := dial("identity", s.Upstream.IdentityAddr)
	if err != nil {
		return nil, err
	}
	promotionConn, err := dial("promotion", s.Upstream.PromotionAddr)
	if err != nil {
		return nil, err
	}
	listing := listingv1.NewListingServiceClient(domainConn)
	c.Listing = NewServiceStockClient(listing)
	c.Stock = reservationReader{listing}
	c.Address = identityv1.NewAddressServiceClient(identityConn)
	c.Voucher = NewServicePromotionClient(promotionv1.NewVoucherServiceClient(promotionConn))
	c.Flash = NewServiceFlashClient(promotionv1.NewFlashSaleServiceClient(promotionConn))
	c.Xu = NewServiceXuClient(promotionv1.NewXuServiceClient(promotionConn))
	return c, nil
}

func (c *Clients) Close() {
	for _, conn := range c.conns {
		_ = conn.Close()
	}
}

// DomainClient interface for testability
type DomainClient interface {
	GetListing(ctx context.Context, req *listingv1.GetListingRequest, opts ...grpc.CallOption) (*listingv1.GetListingResponse, error)
	ReserveStock(ctx context.Context, req *listingv1.ReserveStockRequest, opts ...grpc.CallOption) (*listingv1.ReserveStockResponse, error)
	ReleaseStock(ctx context.Context, req *listingv1.ReleaseStockRequest, opts ...grpc.CallOption) (*listingv1.ReleaseStockResponse, error)
	// CommitReservation makes an active reservation permanent in the listing service so its
	// TTL sweep never restores the stock of a placed order.
	CommitReservation(ctx context.Context, req *listingv1.CommitReservationRequest, opts ...grpc.CallOption) (*listingv1.CommitReservationResponse, error)
	ReturnStock(ctx context.Context, req *listingv1.ReturnStockRequest, opts ...grpc.CallOption) (*listingv1.ReturnStockResponse, error)
}

type ReservationReader interface {
	BatchGetReservations(ctx context.Context, req *listingv1.BatchGetReservationsRequest, opts ...grpc.CallOption) (*listingv1.BatchGetReservationsResponse, error)
}

type reservationReader struct {
	listing listingv1.ListingServiceClient
}

func (r reservationReader) BatchGetReservations(ctx context.Context, req *listingv1.BatchGetReservationsRequest, opts ...grpc.CallOption) (*listingv1.BatchGetReservationsResponse, error) {
	return r.listing.BatchGetReservations(sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, stockServiceScope), req, opts...)
}

// BundleClient is the bundle read of the listing service's ListingService. The stock client returned by
// NewServiceStockClient implements it when its inner client does.
type BundleClient interface {
	GetBundle(ctx context.Context, req *listingv1.GetBundleRequest, opts ...grpc.CallOption) (*listingv1.GetBundleResponse, error)
}

// serviceStockClient marks exactly the stock-changing RPCs AsService and leaves
// every other call (GetListing) untouched, so a buyer's read still forwards the
// buyer principal while stock changes carry the order service's own authority.
type serviceStockClient struct {
	DomainClient
}

// NewServiceStockClient wraps inner so ReserveStock, CommitReservation, ReleaseStock and ReturnStock are sent as
// the order service's service principal, in a buyer's request and in background
// compensation/sweeping alike.
func NewServiceStockClient(inner DomainClient) DomainClient {
	if inner == nil {
		return nil
	}
	if already, ok := inner.(serviceStockClient); ok {
		return already
	}
	return serviceStockClient{DomainClient: inner}
}

func (c serviceStockClient) ReserveStock(ctx context.Context, req *listingv1.ReserveStockRequest, opts ...grpc.CallOption) (*listingv1.ReserveStockResponse, error) {
	return c.DomainClient.ReserveStock(sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, stockServiceScope), req, opts...)
}

func (c serviceStockClient) ReleaseStock(ctx context.Context, req *listingv1.ReleaseStockRequest, opts ...grpc.CallOption) (*listingv1.ReleaseStockResponse, error) {
	return c.DomainClient.ReleaseStock(sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, stockServiceScope), req, opts...)
}

func (c serviceStockClient) CommitReservation(ctx context.Context, req *listingv1.CommitReservationRequest, opts ...grpc.CallOption) (*listingv1.CommitReservationResponse, error) {
	return c.DomainClient.CommitReservation(sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, stockServiceScope), req, opts...)
}

func (c serviceStockClient) ReturnStock(ctx context.Context, req *listingv1.ReturnStockRequest, opts ...grpc.CallOption) (*listingv1.ReturnStockResponse, error) {
	return c.DomainClient.ReturnStock(sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, stockServiceScope), req, opts...)
}

func (c serviceStockClient) GetListing(ctx context.Context, req *listingv1.GetListingRequest, opts ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	if p, ok := auth.FromContext(ctx); !ok || p.Anonymous() {
		ctx = sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, listingReadScope)
	}
	return c.DomainClient.GetListing(ctx, req, opts...)
}

func (c serviceStockClient) GetBundle(ctx context.Context, req *listingv1.GetBundleRequest, opts ...grpc.CallOption) (*listingv1.GetBundleResponse, error) {
	inner, ok := c.DomainClient.(BundleClient)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "domain client has no bundle read")
	}
	if p, ok := auth.FromContext(ctx); !ok || p.Anonymous() {
		ctx = sdkupstream.WithServicePrincipal(ctx, servicePrincipalID, listingReadScope)
	}
	return inner.GetBundle(ctx, req, opts...)
}
