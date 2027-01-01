package order_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type originLine struct {
	listing, seller string
	price           int64
	from            identityv1.Province
}

type originRig struct {
	svc    *order.OrderService
	domain *bundleDomain
	orders *fake.InMemoryOrderRepository
	now    time.Time
}

func newOriginRig(t *testing.T, lines ...originLine) *originRig {
	t.Helper()
	r := &originRig{orders: fake.NewInMemoryOrderRepository(), now: time.Date(2026, 10, 16, 5, 0, 0, 0, time.UTC)}
	stock := map[string]int32{}
	listings := map[string]*listingv1.Listing{}
	cart := fake.NewInMemoryCartRepository()
	for _, l := range lines {
		stock[l.listing] = 10
		listings[l.listing] = pubListing(l.listing, l.seller, l.price, 10)
		listings[l.listing].ShipFromProvince = l.from
		if _, err := cart.AddItem(context.Background(), store.CartItem{UserID: "buyer_1", ListingID: l.listing, SellerID: l.seller, UnitPrice: l.price, Quantity: 1}); err != nil {
			t.Fatal(err)
		}
	}
	r.domain = &bundleDomain{Domain: upstreamtest.NewDomain(stock), listings: listings, getErr: map[string]error{}}
	sagas := fake.NewInMemorySagaRepository()
	sagas.BindOrders(r.orders)
	r.svc = newSvc(t, r.orders, cart, nil, nil, r.domain, &pvAddr{addrs: []*identityv1.Address{pvOther()}}, slog.New(slog.DiscardHandler),
		order.WithSagaRepository(sagas),
		order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(r.orders, sagas)),
		order.WithClock(func() time.Time { return r.now }))
	return r
}

func (r *originRig) preview(t *testing.T) (map[string]int64, int64) {
	t.Helper()
	resp, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", "addr_other", nil)
	if err != nil {
		t.Fatal(err)
	}
	fees := map[string]int64{}
	for _, g := range resp.GetGroups() {
		fees[g.GetSellerId()] = g.GetShippingFee()
	}
	return fees, resp.GetTotalAmount()
}

func (r *originRig) place(t *testing.T, opts ...order.CheckoutOption) ([]store.Order, error) {
	t.Helper()
	return r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", store.Address{Province: int32(identityv1.Province_PROVINCE_DA_NANG), WardCode: "20242"}, nil, 2, "", opts...)
}

func checkFees(t *testing.T, r *originRig, want map[string]int64) []store.Order {
	t.Helper()
	fees, total := r.preview(t)
	placed, err := r.place(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(placed) != len(want) || len(fees) != len(want) {
		t.Fatalf("%d orders and %d quotes, want %d", len(placed), len(fees), len(want))
	}
	var charged int64
	for _, o := range placed {
		if o.ShippingFee != want[o.SellerID] || fees[o.SellerID] != want[o.SellerID] {
			t.Errorf("fee of %s: preview %d, order %d, want %d", o.SellerID, fees[o.SellerID], o.ShippingFee, want[o.SellerID])
		}
		charged += o.TotalAmount
	}
	if charged != total {
		t.Errorf("preview total %d, orders sum to %d", total, charged)
	}
	return placed
}

func TestTwoShopsAreChargedFromTheirProvinces(t *testing.T) {
	r := newOriginRig(t,
		originLine{"l-dn", "sa", 100000, identityv1.Province_PROVINCE_DA_NANG},
		originLine{"l-hn", "sb", 100000, identityv1.Province_PROVINCE_HA_NOI})
	checkFees(t, r, map[string]int64{"sa": 20000, "sb": 35000})
}

func TestTheFreeLimitCountsPerShop(t *testing.T) {
	r := newOriginRig(t,
		originLine{"l-hn", "sa", 500000, identityv1.Province_PROVINCE_HA_NOI},
		originLine{"l-dn", "sb", 499999, identityv1.Province_PROVINCE_DA_NANG})
	checkFees(t, r, map[string]int64{"sa": 0, "sb": 20000})
}

func TestAnUnknownOriginCostsTheHighestFee(t *testing.T) {
	r := newOriginRig(t, originLine{"l", "sa", 100000, identityv1.Province_PROVINCE_UNSPECIFIED})
	if fees, _ := r.preview(t); fees["sa"] != 35000 {
		t.Errorf("fee %d, want 35000", fees["sa"])
	}
	if placed, err := r.place(t); !errors.Is(err, order.ErrShipFromUnknown) || len(placed) != 0 {
		t.Fatalf("placed %d orders, err %v; want ErrShipFromUnknown", len(placed), err)
	}
}

func TestAMovedShopRefusesTheOldTotal(t *testing.T) {
	r := newOriginRig(t, originLine{"l", "sa", 100000, identityv1.Province_PROVINCE_DA_NANG})
	_, total := r.preview(t)
	r.domain.listings["l"].ShipFromProvince = identityv1.Province_PROVINCE_HA_NOI
	placed, err := r.place(t, order.WithXu(0, &total))
	if !errors.Is(err, order.ErrXuAmountChanged) || len(placed) != 0 {
		t.Fatalf("placed %d orders, err %v; want a refused total", len(placed), err)
	}
	if kept, _ := r.orders.ListBuyerOrders(context.Background(), "buyer_1", 0); len(kept) != 0 {
		t.Fatalf("%d orders exist, want none", len(kept))
	}
	if got := r.domain.Stock("l"); got != 10 {
		t.Errorf("stock %d, want 10", got)
	}
}

func TestLinesOfOneSellerUseTheFirstKnownProvince(t *testing.T) {
	r := newOriginRig(t,
		originLine{"l-unknown", "sa", 1000, identityv1.Province_PROVINCE_UNSPECIFIED},
		originLine{"l-dn", "sa", 1000, identityv1.Province_PROVINCE_DA_NANG})
	if fees, _ := r.preview(t); fees["sa"] != 20000 {
		t.Errorf("fee %d, want 20000", fees["sa"])
	}
	if placed, err := r.place(t); !errors.Is(err, order.ErrShipFromUnknown) || len(placed) != 0 {
		t.Fatalf("placed %d orders, err %v; want ErrShipFromUnknown", len(placed), err)
	}
}
