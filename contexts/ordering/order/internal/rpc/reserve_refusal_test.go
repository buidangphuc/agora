package rpc_test

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type draftListingServer struct {
	listingv1.UnimplementedListingServiceServer
	reserved []*listingv1.ReserveStockRequest
	released int
}

func (s *draftListingServer) GetListing(_ context.Context, in *listingv1.GetListingRequest) (*listingv1.GetListingResponse, error) {
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{
		Id: in.GetId(), SellerId: "s1", Price: 1000, Stock: 5, Status: listingv1.ListingStatus_LISTING_STATUS_DRAFT,
		ShopId: "shop_s1", ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI,
	}}, nil
}

func (s *draftListingServer) ReserveStock(_ context.Context, in *listingv1.ReserveStockRequest) (*listingv1.ReserveStockResponse, error) {
	s.reserved = append(s.reserved, in)
	return nil, status.Error(codes.FailedPrecondition, "listing is not reservable")
}

func (s *draftListingServer) ReleaseStock(context.Context, *listingv1.ReleaseStockRequest) (*listingv1.ReleaseStockResponse, error) {
	s.released++
	return &listingv1.ReleaseStockResponse{Success: true}, nil
}

func dialListing(t *testing.T, srv listingv1.ListingServiceServer) upstream.DomainClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	listingv1.RegisterListingServiceServer(s, srv)
	t.Cleanup(s.Stop)
	go func() { _ = s.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///listing",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return upstream.NewServiceStockClient(listingv1.NewListingServiceClient(conn))
}

func TestReserveNotReservableIsADecline(t *testing.T) {
	listing := &draftListingServer{}
	orders := fake.NewInMemoryOrderRepository()
	carts := fake.NewInMemoryCartRepository()
	sagas := fake.NewInMemorySagaRepository()
	if _, err := carts.AddItem(t.Context(), store.CartItem{
		UserID: "buyer_1", ListingID: "lst_1", Quantity: 1, UnitPrice: 1000, SellerID: "s1", Title: "item",
	}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, orders, carts, nil, nil, dialListing(t, listing), nil, nil, order.WithSagaRepository(sagas))
	h := newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil)

	_, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{})

	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("checkout of a draft listing = %v, want ResourceExhausted", err)
	}
	if len(listing.reserved) != 1 || listing.released != 0 {
		t.Fatalf("listing got %d reserves and %d releases, want 1 and 0", len(listing.reserved), listing.released)
	}
	res, err := sagas.GetReservation(t.Context(), listing.reserved[0].GetReservationId())
	if err != nil || res.Status != store.ReservationStatusFailed {
		t.Fatalf("reservation = %+v (%v), want FAILED", res, err)
	}
	if placed, err := orders.ListBuyerOrders(t.Context(), "buyer_1", 0); err != nil || len(placed) != 0 {
		t.Fatalf("orders = %v (%v), want none", placed, err)
	}
	if left, err := carts.GetCart(t.Context(), "buyer_1"); err != nil || len(left) != 1 {
		t.Fatalf("cart = %v (%v), want the line kept", left, err)
	}
}
