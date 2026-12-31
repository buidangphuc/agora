package order_test

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type holdState int

const (
	holdExpires holdState = iota + 1
	holdKept
	holdUsed
	holdReleased
)

type holdBook map[string]holdState

func (b holdBook) reserve(id string) bool {
	if _, known := b[id]; !known {
		b[id] = holdExpires
	}
	return b[id] != holdReleased
}

func (b holdBook) expire() {
	for id, st := range b {
		if st == holdExpires {
			b[id] = holdReleased
		}
	}
}

func (b holdBook) in(st holdState) []string {
	var ids []string
	for id, got := range b {
		if got == st {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

type voucherBook struct {
	holdBook
	catalog map[string]msVoucher
}

func (v voucherBook) ValidateAndReserve(_ context.Context, in *promotionv1.ValidateAndReserveRequest, _ ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	voucher, ok := v.catalog[in.GetCode()]
	if !ok || voucher.sellerID != in.GetSellerId() || !v.reserve(in.GetReservationId()) {
		return &promotionv1.ValidateAndReserveResponse{Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE}, nil
	}
	return &promotionv1.ValidateAndReserveResponse{Valid: true, DiscountAmount: voucher.discount, Scope: voucher.scope, SellerId: voucher.sellerID}, nil
}

func (v voucherBook) BindReservation(_ context.Context, in *promotionv1.BindReservationRequest, _ ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	id := in.GetReservationId()
	if v.holdBook[id] == holdExpires {
		v.holdBook[id] = holdKept
	}
	return &promotionv1.BindReservationResponse{Bound: v.holdBook[id] == holdKept}, nil
}

func (v voucherBook) CommitReservation(_ context.Context, in *promotionv1.CommitReservationRequest, _ ...grpc.CallOption) (*promotionv1.CommitReservationResponse, error) {
	id := in.GetReservationId()
	if st := v.holdBook[id]; st == holdExpires || st == holdKept {
		v.holdBook[id] = holdUsed
	}
	return &promotionv1.CommitReservationResponse{Committed: v.holdBook[id] == holdUsed}, nil
}

func (v voucherBook) ReleaseReservation(_ context.Context, in *promotionv1.ReleaseReservationRequest, _ ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error) {
	id := in.GetReservationId()
	if st := v.holdBook[id]; st == holdExpires || st == holdKept || st == holdUsed {
		v.holdBook[id] = holdReleased
	}
	return &promotionv1.ReleaseReservationResponse{Released: v.holdBook[id] == holdReleased}, nil
}

type flashBook struct {
	holdBook
	sales map[string]*promotionv1.GetActiveFlashSaleResponse
}

func (f flashBook) GetActiveFlashSale(_ context.Context, in *promotionv1.GetActiveFlashSaleRequest, _ ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error) {
	if sale, ok := f.sales[in.GetListingId()]; ok {
		return sale, nil
	}
	return &promotionv1.GetActiveFlashSaleResponse{}, nil
}

func (f flashBook) ReserveFlashSaleStock(_ context.Context, in *promotionv1.ReserveFlashSaleStockRequest, _ ...grpc.CallOption) (*promotionv1.ReserveFlashSaleStockResponse, error) {
	return &promotionv1.ReserveFlashSaleStockResponse{Reserved: f.reserve(in.GetReservationId())}, nil
}

func (f flashBook) CommitFlashSaleStock(_ context.Context, in *promotionv1.CommitFlashSaleStockRequest, _ ...grpc.CallOption) (*promotionv1.CommitFlashSaleStockResponse, error) {
	id := in.GetReservationId()
	if f.holdBook[id] == holdExpires {
		f.holdBook[id] = holdKept
	}
	return &promotionv1.CommitFlashSaleStockResponse{Committed: f.holdBook[id] == holdKept}, nil
}

func (f flashBook) ReleaseFlashSaleStock(_ context.Context, in *promotionv1.ReleaseFlashSaleStockRequest, _ ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error) {
	id := in.GetReservationId()
	if _, known := f.holdBook[id]; known {
		f.holdBook[id] = holdReleased
	}
	return &promotionv1.ReleaseFlashSaleStockResponse{Released: f.holdBook[id] == holdReleased}, nil
}

const (
	conservationTTL      = 15 * time.Minute
	conservationDeadline = 24 * time.Hour
)

var faultyCalls = []string{
	"cart.get", "cart.remove", "listing.get", "stock.reserve", "stock.commit", "stock.release",
	"voucher.reserve", "voucher.bind", "voucher.release",
	"flash.get", "flash.reserve", "flash.commit", "flash.release",
	"saga.create", "saga.status", "saga.recordVouchers", "saga.clearVoucher", "saga.recordFlash", "saga.clearFlash",
	"reservation.create", "reservation.status", "reservation.list", "orders.place", "order.get",
}

var outages = [][]string{
	{},
	{"stock.reserve", "stock.commit", "stock.release"},
	{"voucher.reserve", "voucher.bind", "voucher.release", "flash.get", "flash.reserve", "flash.commit", "flash.release"},
	{"voucher.release", "flash.release"},
	{"orders.place", "order.get"},
	{"saga.status", "saga.clearVoucher", "saga.clearFlash", "reservation.status", "orders.place", "order.get"},
}

type stockWorld struct {
	initial  map[string]int32
	tape     *callTape
	domain   *upstreamtest.Domain
	orders   *fake.InMemoryOrderRepository
	vouchers voucherBook
	flash    flashBook
	svc      *order.OrderService
}

func newStockWorld(t testing.TB) *stockWorld {
	w := &stockWorld{
		initial:  map[string]int32{"lst_a": 40, "lst_b": 20},
		tape:     &callTape{},
		orders:   fake.NewInMemoryOrderRepository(),
		vouchers: voucherBook{holdBook{}, msCatalog()},
		flash:    flashBook{holdBook{}, map[string]*promotionv1.GetActiveFlashSaleResponse{"lst_a": activeSale("", 1000)}},
	}
	w.domain = upstreamtest.NewDomain(w.initial)
	sagas := fake.NewInMemorySagaRepository()
	sagas.BindOrders(w.orders)
	listings := &pricedDomain{Domain: w.domain, listings: map[string]*listingv1.Listing{
		"lst_a": {Id: "lst_a", Price: 1500, SellerId: "sa", Stock: 40},
		"lst_b": {Id: "lst_b", Price: 2000, SellerId: "sb", Stock: 20},
	}}
	cart := &fakeCartRepo{items: []store.CartItem{
		{ID: "ci_a", ListingID: "lst_a", Quantity: 2, SellerID: "sa", UnitPrice: 1000},
		{ID: "ci_b", ListingID: "lst_b", Quantity: 1, SellerID: "sb", UnitPrice: 2000},
	}}
	w.svc = newSvc(t, tapedOrders{w.orders, w.tape}, tapedCart{cart, w.tape}, nil, nil, tapedDomain{listings, w.tape}, nil, slog.New(slog.DiscardHandler),
		order.WithSagaRepository(tapedSagas{&recordingSagaRepo{SagaRepository: sagas}, w.tape}),
		order.WithOrderPlacer(tapedPlacer{fake.NewInMemoryOrderPlacer(w.orders, sagas), w.tape, w.orders, ""}),
		order.WithPromotionClient(tapedPromo{w.vouchers, w.tape}),
		order.WithOrderFlashSaleClient(tapedFlash{w.flash, w.tape}),
		order.WithReservationTTL(conservationTTL),
		order.WithPaymentDeadline(conservationDeadline),
		order.WithReleaseRetry(0, 1, 1))
	return w
}

func (w *stockWorld) underFaults(t *rapid.T, do func(ctx context.Context)) {
	w.tape.faults = map[string]callFault{}
	for _, call := range rapid.SampledFrom(outages).Draw(t, "outage") {
		w.tape.faults[call] = callFault{mode: rapid.SampledFrom([]string{"before", "after"}).Draw(t, "outageFault"), from: 1}
	}
	for range rapid.IntRange(0, 3).Draw(t, "faults") {
		w.tape.faults[rapid.SampledFrom(faultyCalls).Draw(t, "faultyCall")] = callFault{
			mode: rapid.SampledFrom([]string{"before", "after", "refuse", "cancel", "panic"}).Draw(t, "fault"),
			from: rapid.IntRange(1, 2).Draw(t, "fromCall"),
		}
	}
	w.run(do)
	w.tape.faults = nil
}

func (w *stockWorld) run(do func(ctx context.Context)) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.tape.calls, w.tape.cancel = nil, cancel
	defer func() {
		if p := recover(); p != nil && p != "boom" {
			panic(p)
		}
	}()
	do(ctx)
}

func (w *stockWorld) all(t *rapid.T) []store.Order {
	got, err := w.orders.ListBuyerOrders(context.Background(), "buyer_1", 0)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b store.Order) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.SellerID, b.SellerID)
	})
	return got
}

func (w *stockWorld) soldByLiveOrders(t *rapid.T) map[string]int32 {
	sold := map[string]int32{}
	for _, o := range w.all(t) {
		if o.Status == store.OrderStatusCancelled {
			continue
		}
		for _, it := range o.Items {
			sold[it.ListingID] += it.Quantity
		}
	}
	return sold
}

func (w *stockWorld) checkout(t *rapid.T) {
	var opts []order.CheckoutOption
	if key := rapid.SampledFrom([]string{"", "key-1", "key-2"}).Draw(t, "key"); key != "" {
		opts = append(opts, order.WithIdempotencyKey(key))
	}
	items := rapid.SampledFrom([][]string{nil, {"ci_a"}, {"ci_b"}}).Draw(t, "items")
	var shop []*orderv1.ShopVoucher
	if rapid.Bool().Draw(t, "shopVoucher") {
		shop = []*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}
	}
	platform := rapid.SampledFrom([]string{"", "PLAT"}).Draw(t, "platformVoucher")
	if shop != nil || platform != "" {
		opts = append(opts, order.WithVouchers(shop, platform))
	}
	method := rapid.SampledFrom([]int32{1, 2}).Draw(t, "paymentMethod")
	w.underFaults(t, func(ctx context.Context) {
		_, _ = w.svc.CreateOrdersFromCart(ctx, "buyer_1", addr(), items, method, "", opts...)
	})
}

func (w *stockWorld) drawOrder(t *rapid.T) string {
	placed := w.all(t)
	if len(placed) == 0 {
		t.Skip("no order yet")
	}
	return placed[rapid.IntRange(0, len(placed)-1).Draw(t, "order")].ID
}

func (w *stockWorld) pay(t *rapid.T) {
	_, _ = w.orders.UpdateOrderStatusFrom(context.Background(), w.drawOrder(t), store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, "")
}

func (w *stockWorld) cancel(t *rapid.T) {
	id := w.drawOrder(t)
	w.underFaults(t, func(ctx context.Context) { _, _ = w.svc.CancelOrder(ctx, id) })
}

func (w *stockWorld) sweepAll(ctx context.Context, at time.Time) {
	_, _ = w.svc.SweepExpiredReservations(ctx, at)
	_ = w.svc.SweepOwedReleases(ctx, at)
}

func (w *stockWorld) sweep(t *rapid.T) {
	later := rapid.SampledFrom([]time.Duration{0, time.Minute, conservationTTL + time.Minute}).Draw(t, "after")
	w.underFaults(t, func(ctx context.Context) { w.sweepAll(ctx, time.Now().Add(later)) })
}

func (w *stockWorld) expireUnpaid(t *rapid.T) {
	w.underFaults(t, func(ctx context.Context) { w.svc.SweepLifecycle(ctx, time.Now().Add(conservationDeadline+time.Minute)) })
}

func (w *stockWorld) expireUpstreamHolds(*rapid.T) {
	w.domain.Sweep()
	w.vouchers.expire()
	w.flash.expire()
}

func (w *stockWorld) neverOversold(t *rapid.T) {
	for listing, sold := range w.soldByLiveOrders(t) {
		if left := w.domain.Stock(listing); left < 0 || left+sold > w.initial[listing] {
			t.Fatalf("%s: stock %d plus %d sold exceeds the initial %d", listing, left, sold, w.initial[listing])
		}
	}
}

func (w *stockWorld) drain() {
	for range 4 {
		w.run(func(ctx context.Context) {
			w.sweepAll(ctx, time.Now().Add(conservationTTL+time.Hour))
			w.svc.SweepLifecycle(ctx, time.Now())
		})
	}
}

func (w *stockWorld) requireNothingLeaked(t *rapid.T) {
	sold := w.soldByLiveOrders(t)
	for listing, initial := range w.initial {
		if left := w.domain.Stock(listing); left+sold[listing] != initial {
			t.Errorf("%s: stock %d plus %d of live orders, want the initial %d", listing, left, sold[listing], initial)
		}
	}

	flash, open, used := map[string]bool{}, map[string]bool{}, map[string]bool{}
	livePlatform, livePaid, cancelledPaid := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, o := range w.all(t) {
		vouchers := open
		if o.PaidAt != nil {
			vouchers = used
		}
		live := o.Status != store.OrderStatusCancelled
		if live && o.VoucherCode != "" {
			vouchers[o.ID] = true
		}
		if o.PlatformVoucherCode != "" {
			id := "platform:" + o.CheckoutID
			livePlatform[id] = livePlatform[id] || live
			livePaid[id] = livePaid[id] || live && o.PaidAt != nil
			cancelledPaid[id] = cancelledPaid[id] || !live && o.PaidAt != nil
		}
		for _, it := range o.Items {
			if live && it.ListingID == "lst_a" {
				flash[order.FlashReservationID(o.ID, it.ListingID, it.VariantID)] = true
			}
		}
	}
	committed := w.vouchers.in(holdUsed)
	for id, live := range livePlatform {
		switch {
		case !live:
		case livePaid[id] || cancelledPaid[id] && slices.Contains(committed, id):
			used[id] = true
		default:
			open[id] = true
		}
	}
	for id := range used {
		delete(open, id)
	}
	for _, c := range []struct {
		what string
		got  []string
		want map[string]bool
	}{
		{"flash holds", w.flash.in(holdKept), flash},
		{"open voucher holds", w.vouchers.in(holdKept), open},
		{"used vouchers", w.vouchers.in(holdUsed), used},
	} {
		if want := slices.Sorted(maps.Keys(c.want)); !slices.Equal(c.got, want) {
			t.Errorf("%s = %v, want those of the orders %v", c.what, c.got, want)
		}
	}
}

func TestStockAndHoldsAreConservedOnceTheSweepsHaveDrained(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		w := newStockWorld(t)
		rt.Repeat(map[string]func(*rapid.T){
			"":                    w.neverOversold,
			"checkout":            w.checkout,
			"checkoutAgain":       w.checkout,
			"checkoutOnceMore":    w.checkout,
			"pay":                 w.pay,
			"cancel":              w.cancel,
			"sweep":               w.sweep,
			"expireUnpaid":        w.expireUnpaid,
			"expireUpstreamHolds": w.expireUpstreamHolds,
		})
		w.expireUpstreamHolds(rt)
		w.drain()
		w.requireNothingLeaked(rt)
	})
}
