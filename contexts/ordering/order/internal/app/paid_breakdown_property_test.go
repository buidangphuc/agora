package app_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type shopCart struct {
	*upstreamtest.Domain
	order.OrderFlashClient
	store.CartRepository
	identityv1.AddressServiceClient
	lines            []store.CartItem
	discountByCode   map[string]int64
	cartTotal        int64
	platformDiscount int64
}

func (c *shopCart) GetListing(_ context.Context, in *listingv1.GetListingRequest, _ ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	for _, l := range c.lines {
		if l.ListingID == in.GetId() {
			return &listingv1.GetListingResponse{Listing: &listingv1.Listing{Id: l.ListingID, Price: l.UnitPrice, SellerId: l.SellerID, Stock: 100, ShopId: "shop_" + l.SellerID, ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI}}, nil
		}
	}
	return nil, status.Error(codes.NotFound, "listing not found")
}

func (c *shopCart) GetCart(context.Context, string) ([]store.CartItem, error) { return c.lines, nil }
func (c *shopCart) RemoveItems(context.Context, string, []string) error       { return nil }

func (c *shopCart) GetActiveFlashSale(context.Context, *promotionv1.GetActiveFlashSaleRequest, ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error) {
	return &promotionv1.GetActiveFlashSaleResponse{}, nil
}

type cartVouchers struct {
	order.PromotionClient
	discountByCode map[string]int64
}

func (v cartVouchers) ValidateAndReserve(_ context.Context, in *promotionv1.ValidateAndReserveRequest, _ ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	scope := promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM
	if in.GetSellerId() != "" {
		scope = promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP
	}
	return &promotionv1.ValidateAndReserveResponse{Valid: true, DiscountAmount: v.discountByCode[in.GetCode()], Scope: scope, SellerId: in.GetSellerId()}, nil
}

func (cartVouchers) BindReservation(context.Context, *promotionv1.BindReservationRequest, ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	return &promotionv1.BindReservationResponse{Bound: true}, nil
}

func drawShopCart(t *rapid.T, maxShopPercent, maxPlatformPercent int64) *shopCart {
	c := &shopCart{discountByCode: map[string]int64{}}
	stock := map[string]int32{}
	for i := range rapid.IntRange(1, 4).Draw(t, "shops") {
		seller := fmt.Sprintf("shop-%d", i)
		l := store.CartItem{
			ID: "line-" + seller, ListingID: "listing-" + seller, SellerID: seller,
			UnitPrice: rapid.Int64Range(1, 1_000_000).Draw(t, "price"),
			Quantity:  rapid.Int32Range(1, 5).Draw(t, "quantity"),
		}
		subtotal := l.UnitPrice * int64(l.Quantity)
		c.lines = append(c.lines, l)
		c.cartTotal += subtotal
		c.discountByCode[seller] = rapid.Int64Range(0, subtotal*maxShopPercent/100).Draw(t, "shopDiscount")
		stock[l.ListingID] = 100
	}
	c.platformDiscount = rapid.Int64Range(0, c.cartTotal*maxPlatformPercent/100).Draw(t, "platformDiscount")
	c.discountByCode["PLATFORM"] = c.platformDiscount
	c.Domain = upstreamtest.NewDomain(stock)
	return c
}

func (c *shopCart) placeOrders(t *rapid.T) []store.Order {
	orders, sagas := fake.NewInMemoryOrderRepository(), fake.NewInMemorySagaRepository()
	svc, err := order.NewOrderService(orders, c, fake.NewInMemoryReturnRepository(), fake.NewInMemoryShipmentRepository(), c, c, slog.New(slog.DiscardHandler),
		order.WithSagaRepository(sagas), order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(orders, sagas)), order.WithOrderShipper(orders),
		order.WithPromotionClient(cartVouchers{discountByCode: c.discountByCode}), order.WithOrderFlashSaleClient(c), order.WithXuClient(noXu{}))
	if err != nil {
		t.Fatal(err)
	}
	var shops []*orderv1.ShopVoucher
	for _, l := range c.lines {
		shops = append(shops, &orderv1.ShopVoucher{SellerId: l.SellerID, Code: l.SellerID})
	}
	province := rapid.SampledFrom([]int32{1, 48}).Draw(t, "province")
	placed, err := svc.CreateOrdersFromCart(context.Background(), "buyer", store.Address{Province: province}, nil, 2, "", order.WithVouchers(shops, "PLATFORM"))
	if err != nil {
		t.Fatal(err)
	}
	if len(placed) != len(c.lines) {
		t.Fatalf("placed %d orders, want one per shop (%d)", len(placed), len(c.lines))
	}
	return placed
}

func requirePaidEventsCarryTheBreakdown(t *rapid.T, c *shopCart) {
	var platform int64
	for _, o := range c.placeOrders(t) {
		row, err := events.BuildPaidOutboxRow(o)
		if err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var paid orderv1.OrderPaidEvent
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &paid); err != nil {
			t.Fatal(err)
		}
		if paid.ItemsSubtotal == nil || paid.ShippingFee == nil || paid.ShopDiscountAmount == nil || paid.PlatformDiscountAmount == nil {
			t.Fatalf("no price breakdown for items %d, shipping %d, shop discount %d, platform share %d, total %d",
				o.ItemsSubtotal, o.ShippingFee, o.DiscountAmount-o.PlatformDiscountAmount, o.PlatformDiscountAmount, o.TotalAmount)
		}
		if due := paid.GetItemsSubtotal() + paid.GetShippingFee() - paid.GetShopDiscountAmount() - paid.GetPlatformDiscountAmount(); paid.GetTotalAmount() != due {
			t.Fatalf("total = %d, the breakdown adds up to %d", paid.GetTotalAmount(), due)
		}
		if want := c.discountByCode[o.SellerID]; paid.GetShopDiscountAmount() != want {
			t.Fatalf("shop discount of %s = %d, want the voucher's %d", o.SellerID, paid.GetShopDiscountAmount(), want)
		}
		platform += paid.GetPlatformDiscountAmount()
	}
	if platform != c.platformDiscount {
		t.Fatalf("platform shares of the events sum to %d, want the voucher's %d", platform, c.platformDiscount)
	}
}

func TestPaidEventsCarryTheBreakdownWhenTheDiscountsFitEachShopTotal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		requirePaidEventsCarryTheBreakdown(t, drawShopCart(t, 40, 50))
	})
}

type noXu struct{ order.XuClient }
