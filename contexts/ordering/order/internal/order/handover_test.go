package order_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type cartOfOneRig struct {
	svc    *order.OrderService
	domain *bundleDomain
	orders *fake.InMemoryOrderRepository
	sagas  *recordingSagaRepo
	promo  *msPromo
}

func newCartOfOne(t *testing.T, change func(*listingv1.Listing)) cartOfOneRig {
	t.Helper()
	listing := pubListing("lst_a", "sa", 100000, 10)
	change(listing)
	cart := fake.NewInMemoryCartRepository()
	if _, err := cart.AddItem(context.Background(), store.CartItem{UserID: "buyer_1", ListingID: "lst_a", SellerID: "sa", UnitPrice: 100000, Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	r := cartOfOneRig{
		domain: &bundleDomain{Domain: upstreamtest.NewDomain(map[string]int32{"lst_a": 10}), listings: map[string]*listingv1.Listing{"lst_a": listing}, getErr: map[string]error{}},
		orders: fake.NewInMemoryOrderRepository(),
		promo:  newMsPromo(msCatalog()),
	}
	sagas := fake.NewInMemorySagaRepository()
	sagas.BindOrders(r.orders)
	r.sagas = &recordingSagaRepo{SagaRepository: sagas}
	r.svc = newSvc(t, r.orders, cart, nil, nil, r.domain, &pvAddr{addrs: []*identityv1.Address{pvOther()}}, slog.New(slog.DiscardHandler),
		order.WithSagaRepository(r.sagas),
		order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(r.orders, sagas)),
		order.WithPromotionClient(r.promo))
	return r
}

func (r cartOfOneRig) place(opts ...order.CheckoutOption) ([]store.Order, error) {
	address := store.Address{Province: int32(identityv1.Province_PROVINCE_DA_NANG), WardCode: "20242"}
	return r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", address, nil, 2, "PLAT", opts...)
}

func TestCheckoutRefusesACartWithoutAnOrigin(t *testing.T) {
	for name, change := range map[string]func(*listingv1.Listing){
		"no province": func(l *listingv1.Listing) { l.ShipFromProvince = identityv1.Province_PROVINCE_UNSPECIFIED },
		"no shop":     func(l *listingv1.Listing) { l.ShopId = "" },
	} {
		t.Run(name, func(t *testing.T) {
			r := newCartOfOne(t, change)
			if _, err := r.place(); !errors.Is(err, order.ErrShipFromUnknown) {
				t.Fatalf("err = %v, want ErrShipFromUnknown", err)
			}
			if n := r.domain.Reservations(); n != 0 {
				t.Fatalf("%d reservations, want none", n)
			}
			if n := len(r.promo.reserveCalls()); n != 0 {
				t.Fatalf("%d voucher holds, want none", n)
			}
			if ids := r.sagas.sagaIDs(); len(ids) != 0 {
				t.Fatalf("sagas without a key: %v", ids)
			}

			key := order.WithIdempotencyKey("key-1")
			if _, err := r.place(key); !errors.Is(err, order.ErrShipFromUnknown) {
				t.Fatalf("keyed err = %v, want ErrShipFromUnknown", err)
			}
			r.domain.listings["lst_a"].ShopId = "shop_sa"
			r.domain.listings["lst_a"].ShipFromProvince = identityv1.Province_PROVINCE_HA_NOI
			placed, err := r.place(key)
			if err != nil || len(placed) != 1 {
				t.Fatalf("the same key after the listing is complete: %v %+v", err, placed)
			}
		})
	}
}

func TestAPreviewWithoutAnOriginStillAnswers(t *testing.T) {
	r := newCartOfOne(t, func(l *listingv1.Listing) { l.ShipFromProvince = identityv1.Province_PROVINCE_UNSPECIFIED })
	resp, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", "addr_other", nil)
	if err != nil || len(resp.GetGroups()) != 1 || resp.GetTotalAmount() <= 100000 {
		t.Fatalf("preview: %v %+v", err, resp)
	}
}
