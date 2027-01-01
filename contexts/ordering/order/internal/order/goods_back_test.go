package order_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type stockRig struct {
	pg      *pgOutbox
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
	domain  *upstreamtest.Domain
	log     *bytes.Buffer
	svc     *order.OrderService
}

func newStockRig(t *testing.T) *stockRig {
	t.Helper()
	r := &stockRig{pg: newPGOutbox(t.Context(), t), domain: upstreamtest.NewDomain(map[string]int32{"lamp": 10}), log: &bytes.Buffer{}}
	r.orders = r.pg.orders(store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow))
	r.returns = r.pg.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	r.svc = r.worker(t)
	return r
}

func (r *stockRig) worker(t *testing.T) *order.OrderService {
	t.Helper()
	return newSvc(t, r.orders, nil, r.returns, r.domain, nil, slog.New(slog.NewTextHandler(r.log, nil)),
		order.WithPromotionClient(struct{ order.PromotionClient }{}),
		order.WithOrderFlashSaleClient(struct{ order.OrderFlashClient }{}))
}

type soldOrder struct {
	store.Order
	returnID string
}

func (r *stockRig) ship(t *testing.T, id string) {
	t.Helper()
	if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), id, store.OrderStatusShipped,
		[]store.OrderStatus{store.OrderStatusPending}, "TRK-"+id); err != nil {
		t.Fatal(err)
	}
}

func (r *stockRig) returnedUnit(t *testing.T) soldOrder {
	t.Helper()
	ctx := context.Background()
	res := "res-" + uuid.NewString()
	if _, err := r.domain.ReserveStock(ctx, &listingv1.ReserveStockRequest{ListingId: "lamp", Quantity: 1, ReservationId: res}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.domain.CommitReservation(ctx, &listingv1.CommitReservationRequest{ReservationId: res}); err != nil {
		t.Fatal(err)
	}
	o, err := r.orders.CreateOrder(ctx, store.Order{
		BuyerID: "buyer-" + uuid.NewString(), SellerID: "seller-" + uuid.NewString(), TotalAmount: 1000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "lamp", Quantity: 1, UnitPrice: 1000, ReservationID: res}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r.ship(t, o.ID)
	return r.refunded(t, o)
}

func (r *stockRig) refunded(t *testing.T, o store.Order) soldOrder {
	t.Helper()
	ctx := context.Background()
	deliver(t, r.orders, o.ID)
	ret, err := r.returns.CreateReturnCapped(ctx, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Kind: orderv1.ReturnKind_RETURN_KIND_GOODS,
		ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, RequestKey: uuid.NewString(),
		Lines: []store.ClaimLine{{ItemID: o.Items[0].ID, Quantity: 1}},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	by := store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}
	if _, err := r.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, by); err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.RefundReturn(ctx, ret.ID, by); err != nil {
		t.Fatal(err)
	}
	return soldOrder{Order: o, returnID: ret.ID}
}

func (r *stockRig) say(t *testing.T, o soldOrder) orderv1.UndoStockState {
	t.Helper()
	state, err := r.svc.RecordGoodsBack(context.Background(), o.SellerID, o.returnID, []store.ClaimLine{{ItemID: o.Items[0].ID, Quantity: 1}})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (r *stockRig) sweep(t *testing.T, svc *order.OrderService) {
	t.Helper()
	if err := svc.SweepOwedStock(context.Background(), time.Now()); err != nil {
		t.Error(err)
	}
}

func (r *stockRig) state(t *testing.T, o soldOrder) orderv1.UndoStockState {
	t.Helper()
	ret, err := r.returns.GetReturn(context.Background(), o.returnID)
	if err != nil || ret.Undo == nil {
		t.Fatalf("return = %+v, %v", ret, err)
	}
	return ret.Undo.StockState
}

const (
	stockOwed     = orderv1.UndoStockState_UNDO_STOCK_STATE_OWED
	stockReturned = orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED
)

func listingDown(string) error { return status.Error(codes.Unavailable, "listing is down") }

func TestTheStockWaitsForListing(t *testing.T) {
	r := newStockRig(t)
	o := r.returnedUnit(t)
	r.domain.ReturnErr = listingDown
	if got := r.say(t, o); got != stockOwed {
		t.Fatalf("state = %v", got)
	}
	r.sweep(t, r.svc)
	if got := r.state(t, o); got != stockOwed || r.domain.Stock("lamp") != 9 {
		t.Fatalf("state %v, stock %d", got, r.domain.Stock("lamp"))
	}
	r.domain.ReturnErr = nil
	r.sweep(t, r.svc)
	r.sweep(t, r.svc)
	if got := r.state(t, o); got != stockReturned || r.domain.Stock("lamp") != 10 {
		t.Fatalf("state %v, stock %d", got, r.domain.Stock("lamp"))
	}
}

func TestALostAnswerReturnsNothingTwice(t *testing.T) {
	r := newStockRig(t)
	o := r.returnedUnit(t)
	r.domain.ReturnLost = listingDown
	if got := r.say(t, o); got != stockOwed || r.domain.Stock("lamp") != 10 {
		t.Fatalf("state %v, stock %d", got, r.domain.Stock("lamp"))
	}
	r.domain.ReturnLost = nil
	var wg sync.WaitGroup
	for _, svc := range []*order.OrderService{r.svc, r.worker(t)} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.sweep(t, svc)
		}()
	}
	wg.Wait()
	if got := r.state(t, o); got != stockReturned || r.domain.Stock("lamp") != 10 {
		t.Fatalf("state %v, stock %d", got, r.domain.Stock("lamp"))
	}
}

func TestOneRefusedReturnDoesNotStopTheOthers(t *testing.T) {
	r := newStockRig(t)
	sold := []soldOrder{r.returnedUnit(t), r.returnedUnit(t), r.returnedUnit(t)}
	r.domain.ReturnErr = listingDown
	for _, o := range sold {
		r.say(t, o)
	}
	slices.SortFunc(sold, func(a, b soldOrder) int { return strings.Compare("return:"+a.returnID, "return:"+b.returnID) })
	r.domain.ReturnErr = func(key string) error {
		if key == "return:"+sold[0].returnID {
			return status.Error(codes.FailedPrecondition, "the units cannot be returned")
		}
		return nil
	}
	r.log.Reset()
	r.sweep(t, r.svc)
	for i, want := range []orderv1.UndoStockState{stockOwed, stockReturned, stockReturned} {
		if got := r.state(t, sold[i]); got != want {
			t.Errorf("return %d is %v, want %v", i, got, want)
		}
	}
	logged := r.log.String()
	if !strings.Contains(logged, "level=ERROR") || !strings.Contains(logged, "return:"+sold[0].returnID) || !strings.Contains(logged, "FailedPrecondition") {
		t.Errorf("log = %s", logged)
	}
	for _, id := range []string{sold[0].BuyerID, sold[0].SellerID} {
		if strings.Contains(logged, id) {
			t.Errorf("the log names a person: %s", logged)
		}
	}
	if _, err := r.pg.pool.Exec(t.Context(), `UPDATE order_undos SET stock_state_at = now() - interval '2 hours' WHERE stock_state = 'owed'`); err != nil {
		t.Fatal(err)
	}
	if got := owedStockGauge(t, r.pg); got != 1 {
		t.Errorf("order.stock_owed = %d, want 1", got)
	}
}

func TestAFlashUnitGoesToTheNormalStock(t *testing.T) {
	r := newStockRig(t)
	flash := &flashRig{
		domain: &pricedDomain{Domain: r.domain, listings: map[string]*listingv1.Listing{"lamp": {Id: "lamp", Price: 500000, SellerId: "s1", Stock: 10}}},
		carts:  fake.NewInMemoryCartRepository(),
		flash:  &holdFake{sales: map[string]*promotionv1.GetActiveFlashSaleResponse{}},
		promo:  &subtotalPromo{fakePromotion: newFakePromotion(1000)},
	}
	flash.flash.events = &flash.events
	flash.svc = newSvc(t, r.orders, flash.carts, r.returns, flash.domain, nil, nil,
		order.WithSagaRepository(r.pg.sagas()),
		order.WithPromotionClient(flash.promo), order.WithOrderFlashSaleClient(flash.flash))
	r.svc = flash.svc
	flash.sale("lamp", 350000)
	flash.addLine(t, "b1", "lamp", 1, 350000)
	orders, err := flash.checkout("b1", "")
	if err != nil || len(orders) != 1 {
		t.Fatalf("checkout: %v", err)
	}
	var held bool
	if err := r.pg.pool.QueryRow(t.Context(), `SELECT flash_held FROM orders WHERE id = $1`, orders[0].ID).Scan(&held); err != nil || !held {
		t.Fatalf("flash_held = %v, %v", held, err)
	}
	r.ship(t, orders[0].ID)
	o := r.refunded(t, orders[0])
	before := r.domain.Stock("lamp")
	if got := r.say(t, o); got != stockReturned || before != 9 || r.domain.Stock("lamp") != 10 {
		t.Fatalf("state %v, stock %d then %d", got, before, r.domain.Stock("lamp"))
	}
	r.sweep(t, r.svc)
	if committed, released := flash.flash.committed, flash.flash.releasedIDs(); len(committed) != 1 || len(released) != 0 {
		t.Errorf("flash holds committed %v, released %v", committed, released)
	}
}

func TestAHungMarkDoesNotHoldTheSeller(t *testing.T) {
	r := newStockRig(t)
	o := r.returnedUnit(t)
	lock, err := r.pg.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	r.domain.ReturnLost = func(key string) error {
		_, err := lock.Exec(context.Background(), `SELECT 1 FROM order_undos WHERE id = $1 FOR UPDATE`, key)
		return err
	}
	said := make(chan orderv1.UndoStockState, 1)
	go func() {
		state, err := r.svc.RecordGoodsBack(context.Background(), o.SellerID, o.returnID, []store.ClaimLine{{ItemID: o.Items[0].ID, Quantity: 1}})
		if err != nil {
			t.Error(err)
		}
		said <- state
	}()
	select {
	case got := <-said:
		if got != stockOwed {
			t.Errorf("state = %v", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("the answer waits for the mark without a limit")
		_ = lock.Rollback(context.Background())
		<-said
	}
}

func owedStockGauge(t *testing.T, pg *pgOutbox) int64 {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOwedStockMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), pg.pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = registration.Unregister() }()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	m := rm.ScopeMetrics[0].Metrics[0]
	if m.Name != "order.stock_owed" {
		t.Fatalf("metric %s", m.Name)
	}
	return m.Data.(metricdata.Gauge[int64]).DataPoints[0].Value
}
