package order_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	sdkauth "github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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

type handOverRig struct {
	svc    *order.OrderService
	orders *store.PostgresOrderRepository
	ships  *store.PostgresShipmentRepository
	pg     *pgOutbox
}

func newHandOverRig(t *testing.T, domain upstream.DomainClient, opts ...order.OrderServiceOption) handOverRig {
	t.Helper()
	pg := newPGOutbox(t.Context(), t)
	r := handOverRig{orders: pg.orders(store.WithShippedOutbox(events.BuildShippedOutboxRow)), ships: pg.shipments(), pg: pg}
	r.svc = newSvc(t, r.orders, nil, nil, r.ships, domain, nil, slog.New(slog.DiscardHandler), opts...)
	return r
}

func (r handOverRig) add(t *testing.T, o store.Order) {
	t.Helper()
	o.BuyerID, o.SellerID = "b", "s"
	if o.Status == 0 {
		o.Status, o.PaymentMethod = store.OrderStatusPaid, onlinePaymentMethod
	}
	if _, err := r.orders.CreateOrder(context.Background(), o); err != nil {
		t.Fatal(err)
	}
}

func (r handOverRig) order(t *testing.T, id string) store.Order {
	t.Helper()
	o, err := r.orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (r handOverRig) shipped(t *testing.T, id string) []*orderv1.OrderShipped {
	t.Helper()
	var out []*orderv1.OrderShipped
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		if row.EventType != events.OrderShippedEventType || row.AggregateID != id {
			continue
		}
		var env eventsv1.EventEnvelope
		ev := &orderv1.OrderShipped{}
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	return out
}

func codesInTurn(all ...string) (order.OrderServiceOption, *int) {
	calls := 0
	return order.WithParcelCodes(func() (string, error) {
		calls++
		return all[min(calls, len(all))-1], nil
	}), &calls
}

func luhnValid(digits string) bool {
	sum := 0
	for i := range len(digits) {
		d := int(digits[len(digits)-1-i] - '0')
		if i%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

func TestEveryHandOverMakesOneCode(t *testing.T) {
	ctx := context.Background()
	r := newHandOverRig(t, nil)
	r.add(t, sendable(store.Order{ID: "ord_shipment"}))
	r.add(t, sendable(store.Order{ID: "ord_status"}))
	if _, err := r.svc.CreateShipment(ctx, "ord_shipment"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.UpdateOrderStatus(ctx, "ord_status", order.ActorSeller, store.OrderStatusShipped); err != nil {
		t.Fatal(err)
	}
	form := regexp.MustCompile(`^CC[0-9]{10}$`)
	for _, id := range []string{"ord_shipment", "ord_status"} {
		code := r.order(t, id).TrackingNumber
		if !form.MatchString(code) || !luhnValid(code[2:]) {
			t.Fatalf("%s: code %q", id, code)
		}
		sh, err := r.ships.GetShipmentByOrderID(ctx, id)
		if err != nil || sh.TrackingCode != code {
			t.Fatalf("%s: shipment %v %+v, want code %s", id, err, sh, code)
		}
		if ev := r.shipped(t, id); len(ev) != 1 || ev[0].GetTrackingCode() != code {
			t.Fatalf("%s: events %v, want one with code %s", id, ev, code)
		}
	}
}

func TestAHandOverWritesNoShipment(t *testing.T) {
	ctx := context.Background()
	r := newHandOverRig(t, nil)
	r.add(t, sendable(store.Order{ID: "ord_s"}))
	shipped, err := r.svc.UpdateOrderStatus(ctx, "ord_s", order.ActorSeller, store.OrderStatusShipped)
	if err != nil {
		t.Fatal(err)
	}
	var shipments int
	if err := r.pg.pool.QueryRow(t.Context(), `SELECT count(*) FROM shipments`).Scan(&shipments); err != nil {
		t.Fatal(err)
	}
	if shipments != 0 {
		t.Fatalf("%d shipments, want none", shipments)
	}
	if ev := r.shipped(t, "ord_s"); len(ev) != 1 || ev[0].GetTrackingCode() != shipped.TrackingNumber || shipped.TrackingNumber == "" {
		t.Fatalf("events %v, want one with code %q", ev, shipped.TrackingNumber)
	}
}

func TestATakenCodeIsMadeAgain(t *testing.T) {
	const taken, free = "CC0000000422", "CC1234567897"
	for constraint, occupy := range map[string]func(t *testing.T, r handOverRig){
		"orders_tracking_number_key": func(t *testing.T, r handOverRig) {
			r.add(t, sendable(store.Order{ID: "ord_other", TrackingNumber: taken}))
		},
		"shipments_tracking_code_key": func(t *testing.T, r handOverRig) {
			r.add(t, sendable(store.Order{ID: "ord_other"}))
			if _, err := r.ships.CreateShipment(context.Background(), store.Shipment{OrderID: "ord_other", TrackingCode: taken}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(constraint, func(t *testing.T) {
			next, calls := codesInTurn(taken, taken, free)
			r := newHandOverRig(t, nil, next)
			occupy(t, r)
			r.add(t, sendable(store.Order{ID: "ord_s"}))
			if _, err := r.svc.CreateShipment(context.Background(), "ord_s"); err != nil {
				t.Fatal(err)
			}
			if *calls != 3 {
				t.Fatalf("%d codes made, want 3", *calls)
			}
			if got := r.order(t, "ord_s").TrackingNumber; got != free {
				t.Fatalf("code %q, want %s", got, free)
			}
			var shipments int
			if err := r.pg.pool.QueryRow(t.Context(), `SELECT count(*) FROM shipments WHERE order_id = 'ord_s'`).Scan(&shipments); err != nil {
				t.Fatal(err)
			}
			if shipments != 1 || len(r.shipped(t, "ord_s")) != 1 {
				t.Fatalf("%d shipments and %d events, want one each", shipments, len(r.shipped(t, "ord_s")))
			}
		})
	}
}

func TestFiveTakenCodesGiveUp(t *testing.T) {
	const taken = "CC0000000422"
	next, calls := codesInTurn(taken)
	r := newHandOverRig(t, nil, next)
	r.add(t, sendable(store.Order{ID: "ord_other", TrackingNumber: taken}))
	r.add(t, sendable(store.Order{ID: "ord_s"}))

	_, err := r.svc.CreateShipment(context.Background(), "ord_s")

	if err == nil || errors.Is(err, store.ErrDuplicateTrackingCode) || !strings.Contains(err.Error(), "no free parcel code after 5 tries") {
		t.Fatalf("err = %v", err)
	}
	if *calls != 5 {
		t.Fatalf("%d codes made, want 5", *calls)
	}
	if o := r.order(t, "ord_s"); o.Status != store.OrderStatusPaid || o.TrackingNumber != "" {
		t.Fatalf("order %+v", o)
	}
	if _, err := r.ships.GetShipmentByOrderID(context.Background(), "ord_s"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Fatalf("shipment: %v", err)
	}
	if ev := r.shipped(t, "ord_s"); len(ev) != 0 {
		t.Fatalf("events %v", ev)
	}
}

type conflictingShipper struct{ calls int }

func (c *conflictingShipper) ShipOrder(context.Context, string, []store.OrderStatus, store.Shipment) (store.Order, store.Shipment, error) {
	c.calls++
	return store.Order{}, store.Shipment{}, store.ErrStatusConflict
}

func TestALostClaimIsNotRepeated(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	if _, err := orders.CreateOrder(context.Background(), sendable(store.Order{ID: "ord_s", SellerID: "s", Status: store.OrderStatusPaid})); err != nil {
		t.Fatal(err)
	}
	shipper := &conflictingShipper{}
	svc := newSvc(t, orders, nil, nil, nil, nil, nil, nil, order.WithOrderShipper(shipper))
	if _, err := svc.CreateShipment(context.Background(), "ord_s"); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}
	if shipper.calls != 1 {
		t.Fatalf("%d calls, want 1", shipper.calls)
	}
}

type hiddenListings struct {
	listingv1.UnimplementedListingServiceServer
	listing *listingv1.Listing
	calls   *[]metadata.MD
}

func (h hiddenListings) GetListing(ctx context.Context, _ *listingv1.GetListingRequest) (*listingv1.GetListingResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	*h.calls = append(*h.calls, md)
	if len(md.Get("x-principal-id")) != 1 || md.Get("x-principal-id")[0] != "service-order" {
		return nil, status.Error(codes.NotFound, "listing not found")
	}
	return &listingv1.GetListingResponse{Listing: h.listing}, nil
}

func serveListings(t *testing.T, srv listingv1.ListingServiceServer) upstream.DomainClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	listingv1.RegisterListingServiceServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	conn, err := sdkupstream.NewClient(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return upstream.NewServiceStockClient(listingv1.NewListingServiceClient(conn))
}

func TestTheOriginIsReadOnceFromListing(t *testing.T) {
	var calls []metadata.MD
	domain := serveListings(t, hiddenListings{listing: &listingv1.Listing{Id: "lst_1", ShopId: "shop_9", ShipFromProvince: identityv1.Province_PROVINCE_DA_NANG}, calls: &calls})
	r := newHandOverRig(t, domain)
	r.add(t, store.Order{ID: "ord_s", ShippingAddress: store.Address{Province: 2}, Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1}}})
	staff := sdkauth.WithPrincipal(context.Background(), sdkauth.Principal{ID: "staff_1", Type: sdkauth.TypeUser, Scopes: []string{"order.edit"}})

	if _, err := r.svc.CreateShipment(staff, "ord_s"); err != nil {
		t.Fatal(err)
	}

	if len(calls) != 1 {
		t.Fatalf("%d listing reads, want 1", len(calls))
	}
	if got := calls[0].Get("x-principal-scopes"); len(got) != 1 || got[0] != "listing.read" {
		t.Fatalf("scopes %v", got)
	}
	ev := r.shipped(t, "ord_s")
	if len(ev) != 1 || ev[0].GetShopId() != "shop_9" || ev[0].GetFromProvince() != identityv1.Province_PROVINCE_DA_NANG {
		t.Fatalf("events %v", ev)
	}
	if o := r.order(t, "ord_s"); o.ShopID != "" || o.ShipFromProvince != 0 {
		t.Fatalf("the order row was changed: shop %q from %d", o.ShopID, o.ShipFromProvince)
	}
}

type answeringDomain struct {
	*upstreamtest.Domain
	listing *listingv1.Listing
	err     error
	reads   int
}

func (d *answeringDomain) GetListing(context.Context, *listingv1.GetListingRequest, ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	d.reads++
	if d.err != nil {
		return nil, d.err
	}
	return &listingv1.GetListingResponse{Listing: d.listing}, nil
}

func unsentOrder() store.Order {
	return store.Order{ID: "ord_s", SellerID: "s", Status: store.OrderStatusPaid, ShippingAddress: store.Address{Province: 2}, Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1}}}
}

func shipUnsent(t *testing.T, domain *answeringDomain, o store.Order) error {
	t.Helper()
	ships := fake.NewInMemoryShipmentRepository()
	orders := fake.NewInMemoryOrderRepositoryWith(ships)
	if _, err := orders.CreateOrder(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, orders, nil, nil, ships, domain, nil, slog.New(slog.DiscardHandler))
	_, err := svc.CreateShipment(context.Background(), o.ID)
	if got, gerr := orders.GetOrder(context.Background(), o.ID); gerr != nil || got.Status != o.Status || got.TrackingNumber != "" {
		t.Fatalf("the order changed: %v %+v", gerr, got)
	}
	if _, serr := ships.GetShipmentByOrderID(context.Background(), o.ID); !errors.Is(serr, store.ErrShipmentNotFound) {
		t.Fatalf("a shipment exists: %v", serr)
	}
	return err
}

func TestAnUnknownOriginIsRefused(t *testing.T) {
	complete := &listingv1.Listing{Id: "lst_1", ShopId: "shop_1", ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI}
	withoutProvince := unsentOrder()
	withoutProvince.ShippingAddress.Province = 0
	withoutItems := unsentOrder()
	withoutItems.Items = nil
	for name, c := range map[string]struct {
		domain *answeringDomain
		order  store.Order
		reads  int
	}{
		"listing not found":          {&answeringDomain{err: status.Error(codes.NotFound, "gone")}, unsentOrder(), 1},
		"no listing in the answer":   {&answeringDomain{}, unsentOrder(), 1},
		"no province in the listing": {&answeringDomain{listing: &listingv1.Listing{Id: "lst_1", ShopId: "shop_1"}}, unsentOrder(), 1},
		"no shop in the listing":     {&answeringDomain{listing: &listingv1.Listing{Id: "lst_1", ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI}}, unsentOrder(), 1},
		"no items":                   {&answeringDomain{listing: complete}, withoutItems, 0},
		"no province of the buyer":   {&answeringDomain{listing: complete}, withoutProvince, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if err := shipUnsent(t, c.domain, c.order); !errors.Is(err, order.ErrShipFromUnknown) {
				t.Fatalf("err = %v, want ErrShipFromUnknown", err)
			}
			if c.domain.reads != c.reads {
				t.Fatalf("%d listing reads, want %d", c.domain.reads, c.reads)
			}
		})
	}
}

func TestAListingOutageIsNotAnUnknownOrigin(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.DeadlineExceeded} {
		err := shipUnsent(t, &answeringDomain{err: status.Error(code, "down")}, unsentOrder())
		if errors.Is(err, order.ErrShipFromUnknown) || status.Code(err) != code {
			t.Fatalf("err = %v, want %v", err, code)
		}
	}
}

func TestACancelledOrderKeepsItsRefusal(t *testing.T) {
	cancelled := unsentOrder()
	cancelled.Status = store.OrderStatusCancelled
	unpaid := unsentOrder()
	unpaid.Status = store.OrderStatusPending
	unpaid.PaymentMethod = store.CodPaymentMethod + 1
	for name, o := range map[string]store.Order{"cancelled": cancelled, "unpaid online": unpaid} {
		t.Run(name, func(t *testing.T) {
			domain := &answeringDomain{err: status.Error(codes.NotFound, "gone")}
			if err := shipUnsent(t, domain, o); !errors.Is(err, order.ErrInvalidStatus) {
				t.Fatalf("err = %v, want ErrInvalidStatus", err)
			}
			if domain.reads != 0 {
				t.Fatalf("%d listing reads, want none", domain.reads)
			}
		})
	}
}
