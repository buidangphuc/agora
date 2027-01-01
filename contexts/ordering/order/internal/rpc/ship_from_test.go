package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type movingShopDomain struct {
	*upstreamtest.Domain
	from identityv1.Province
}

func (d *movingShopDomain) GetListing(_ context.Context, in *listingv1.GetListingRequest, _ ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{Id: in.GetId(), SellerId: "seller_1", Price: 1000, Stock: 10, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, ShopId: "shop_1", ShipFromProvince: d.from}}, nil
}

func TestAnOrderReturnsItsOriginAndPromisedDay(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 16, 5, 0, 0, 0, time.UTC)
	orders := fake.NewInMemoryOrderRepository()
	cart := fake.NewInMemoryCartRepository()
	if _, err := cart.AddItem(ctx, store.CartItem{UserID: "buyer_1", ListingID: "lst_1", SellerID: "seller_1", UnitPrice: 1000, Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	domain := &movingShopDomain{Domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10}), from: identityv1.Province_PROVINCE_HA_NOI}
	sagas := fake.NewInMemorySagaRepository()
	sagas.BindOrders(orders)
	svc := newSvc(t, orders, cart, nil, domain, nil, discardLogger(),
		order.WithSagaRepository(sagas),
		order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(orders, sagas)),
		order.WithClock(func() time.Time { return now }))
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	placed, err := svc.CreateOrdersFromCart(ctx, "buyer_1", store.Address{Province: int32(identityv1.Province_PROVINCE_HAI_PHONG), WardCode: "00004"}, nil, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	domain.from = identityv1.Province_PROVINCE_DA_NANG
	buyer := withPrincipal(ctx, &commonv1.Principal{Id: "buyer_1", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER})
	res, err := h.GetOrder(buyer, &orderv1.GetOrderRequest{Id: placed[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	o := res.GetOrder()
	if o.GetShipFromProvince() != identityv1.Province_PROVINCE_HA_NOI || o.GetShipFromName() != "Hà Nội" || o.GetShippingFee() != 30000 {
		t.Errorf("from %s %q, fee %d", o.GetShipFromProvince(), o.GetShipFromName(), o.GetShippingFee())
	}
	if want := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC); o.GetEstimatedDeliveryAt() == nil || !o.GetEstimatedDeliveryAt().AsTime().Equal(want) {
		t.Errorf("delivery %v, want %v", o.GetEstimatedDeliveryAt(), want)
	}

	old, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), BuyerID: "buyer_1", SellerID: "seller_1"})
	if err != nil {
		t.Fatal(err)
	}
	res, err = h.GetOrder(buyer, &orderv1.GetOrderRequest{Id: old.ID})
	if err != nil {
		t.Fatal(err)
	}
	o = res.GetOrder()
	if o.GetShipFromProvince() != identityv1.Province_PROVINCE_UNSPECIFIED || o.GetShipFromName() != "" || o.GetEstimatedDeliveryAt() != nil {
		t.Errorf("older order: from %s %q, delivery %v", o.GetShipFromProvince(), o.GetShipFromName(), o.GetEstimatedDeliveryAt())
	}
}
