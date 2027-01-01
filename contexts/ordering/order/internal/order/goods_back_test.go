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
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
	if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPending}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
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
	o := r.returnedUnit(t)
	if got := r.say(t, o); got != stockReturned || r.domain.Stock("lamp") != 10 {
		t.Fatalf("state %v, stock %d", got, r.domain.Stock("lamp"))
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
