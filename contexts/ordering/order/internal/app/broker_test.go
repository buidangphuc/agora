package app_test

import (
	"context"
	"fmt"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const brokerWait = 90 * time.Second

func envelopeOf(t *testing.T, eventID, eventType string, fact proto.Message) []byte {
	t.Helper()
	payload, err := proto.Marshal(fact)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: eventType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func (s appSeed) processed(t *testing.T, consumer, eventID string) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), `SELECT count(*) FROM processed_events WHERE consumer = $1 AND event_id = $2`,
		consumer, eventID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunMovesAnOrderToPaidOnceForASettlementProducedBeforeTheFirstStart(t *testing.T) {
	seed := newAppSeed(t)
	brokers := testkit.Redpanda(t)
	paid, last := seed.order(t, 1), seed.order(t, 1)
	settle := func(eventID string, o store.Order) {
		testkit.Produce(t, brokers, "payment.events", o.ID, envelopeOf(t, eventID, "platform.payment.v1.PaymentSettled",
			&paymentv1.PaymentSettled{PaymentId: "pay-" + o.ID, OrderId: o.ID, Status: paymentv1.PaymentStatus_PAYMENT_STATUS_PAID}))
	}
	settle("evt-paid", paid)
	settle("evt-paid", paid)
	settle("evt-last", last)

	waitServing(t, start(t, orderSettings(testkit.FreePort(t), seed.url, brokers)))
	testkit.Eventually(t, brokerWait, func() bool { return seed.processed(t, "order.payment", "evt-last") == 1 })

	for eventID, o := range map[string]store.Order{"evt-paid": paid, "evt-last": last} {
		got, err := seed.orders.GetOrder(context.Background(), o.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != store.OrderStatusPaid || got.PaidAt == nil {
			t.Errorf("%s: status = %v, want PAID", eventID, got.Status)
		}
		if n := len(seed.outboxPayloads(t, o.ID, "OrderPaidEvent")); n != 1 {
			t.Errorf("%s: OrderPaidEvent rows = %d, want 1", eventID, n)
		}
		if n := seed.processed(t, "order.payment", eventID); n != 1 {
			t.Errorf("%s: processed_events rows = %d, want 1", eventID, n)
		}
	}
}

func TestRunFollowsAParcelFromTheBroker(t *testing.T) {
	seed := newAppSeed(t)
	brokers := testkit.Redpanda(t)
	o := seed.order(t, 1, store.OrderStatusPaid, store.OrderStatusShipped)
	at := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	testkit.Produce(t, brokers, "logistics.events", o.TrackingNumber, envelopeOf(t, "evt-delivered", "platform.logistics.v1.ParcelMoved",
		&logisticsv1.ParcelMoved{
			Code: o.TrackingNumber, OrderId: o.ID, Direction: logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
			State: logisticsv1.ParcelState_PARCEL_STATE_DELIVERED, OccurredAt: timestamppb.New(at),
		}))

	waitServing(t, start(t, orderSettings(testkit.FreePort(t), seed.url, brokers)))
	testkit.Eventually(t, brokerWait, func() bool { return seed.processed(t, "order.logistics", "evt-delivered") == 1 })

	got, err := seed.orders.GetOrder(context.Background(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.OrderStatusShipped || got.DeliveredAt == nil || !got.DeliveredAt.Equal(at) {
		t.Errorf("order = status %v delivered at %v, want SHIPPED delivered at %v", got.Status, got.DeliveredAt, at)
	}
}

type auditedReturn struct {
	action, returnID string
	statusAtAudit    store.ReturnStatus
	refundsAtAudit   int
}

type auditStub struct {
	auditv1.UnimplementedAuditServiceServer
	seed  appSeed
	mu    sync.Mutex
	calls []auditedReturn
}

func (a *auditStub) WriteAuditEvent(ctx context.Context, in *auditv1.WriteAuditEventRequest) (*auditv1.WriteAuditEventResponse, error) {
	call := auditedReturn{action: in.GetAction(), returnID: in.GetTargetId()}
	ret, err := a.seed.returns.GetReturn(ctx, call.returnID)
	if err != nil {
		return nil, err
	}
	call.statusAtAudit = ret.Status
	if err := a.seed.pool.QueryRow(ctx, `SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2`,
		ret.OrderID, events.UndoDecidedEventType).Scan(&call.refundsAtAudit); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, call)
	return &auditv1.WriteAuditEventResponse{}, nil
}

func (a *auditStub) of(returnID string) []auditedReturn {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []auditedReturn
	for _, c := range a.calls {
		if c.returnID == returnID {
			out = append(out, c)
		}
	}
	return out
}

func startAuditStub(t *testing.T, seed appSeed) (*auditStub, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stub := &auditStub{seed: seed}
	srv := grpc.NewServer()
	auditv1.RegisterAuditServiceServer(srv, stub)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return stub, lis.Addr().String()
}

func TestRunRefundsAReturnOnceAfterTheAuditWhenTheBuyerWinsTheDispute(t *testing.T) {
	seed := newAppSeed(t)
	brokers := testkit.Redpanda(t)
	audit, auditAddr := startAuditStub(t, seed)
	ctx := context.Background()

	rejected := func() store.OrderReturn {
		o := seed.deliveredOrder(t, 1, store.OrderStatusPaid, store.OrderStatusShipped)
		ret, err := seed.returns.CreateReturn(ctx, store.OrderReturn{
			OrderID: o.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", RefundAmount: 200000,
		})
		if err != nil {
			t.Fatal(err)
		}
		if ret, err = seed.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		return ret
	}
	resolve := func(eventID string, ret store.OrderReturn) {
		testkit.Produce(t, brokers, "engagement.events", "dispute-"+ret.ID, envelopeOf(t, eventID, "platform.engagement.v1.DisputeResolved",
			&engagementv1.DisputeResolved{
				DisputeId: "dispute-" + ret.ID, OrderId: ret.OrderID, ReturnId: ret.ID, ResolverId: "admin",
				Status: engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED,
				Ruling: engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR,
			}))
	}
	won, last := rejected(), rejected()
	resolve("evt-won", won)
	resolve("evt-won", won)
	resolve("evt-last", last)

	s := orderSettings(testkit.FreePort(t), seed.url, brokers)
	s.Audit.Addr = auditAddr
	waitServing(t, start(t, s))
	testkit.Eventually(t, brokerWait, func() bool { return seed.processed(t, "order.dispute", "evt-last") == 1 })

	for _, ret := range []store.OrderReturn{won, last} {
		got, err := seed.returns.GetReturn(ctx, ret.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != store.ReturnStatusRefundDecided || got.RefundAmount != 200000 {
			t.Errorf("return = status %v amount %d, want REFUNDED with 200000", got.Status, got.RefundAmount)
		}
		if n := len(seed.outboxPayloads(t, ret.OrderID, "UndoDecided")); n != 1 {
			t.Errorf("UndoDecided rows = %d, want 1", n)
		}
		want := []auditedReturn{{action: "return.dispute_refund", returnID: ret.ID, statusAtAudit: store.ReturnStatusRejected}}
		if calls := audit.of(ret.ID); !slices.Equal(calls, want) {
			t.Errorf("audit calls = %+v, want one before any change %+v", calls, want)
		}
	}
}

func TestRunPublishesFactsCommittedWhileTheBrokerWasDownOnceAndInOrderPerOrder(t *testing.T) {
	seed := newAppSeed(t)
	ctx := context.Background()
	ob, err := outbox.NewStore(seed.pool, "order_outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	orders := store.NewPostgresOrderRepository(seed.pool, ob,
		store.WithPlacedOutbox(events.BuildPlacedOutboxRow),
		store.WithPaidOutbox(events.BuildPaidOutboxRow),
		store.WithShippedOutbox(events.BuildShippedOutboxRow))

	down := start(t, orderSettings(testkit.FreePort(t), seed.url, deadBroker))
	waitServing(t, down)

	saga, _, err := store.NewPostgresSagaRepository(seed.pool).CreateSaga(ctx, store.Saga{BuyerID: "b"})
	if err != nil {
		t.Fatal(err)
	}
	var toPlace []store.PlacedOrder
	for _, seller := range []string{"s1", "s2"} {
		toPlace = append(toPlace, store.PlacedOrder{Order: store.Order{
			BuyerID: "b", SellerID: seller, TotalAmount: 100000, Currency: "VND", CheckoutID: saga.ID, PaymentMethod: 2,
			Items: []store.OrderItem{{ListingID: "L-" + seller, Quantity: 1, UnitPrice: 100000}},
		}})
	}
	placed, err := orders.PlaceOrders(ctx, saga.ID, toPlace)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []store.Order{placed[1], placed[0]} {
		if _, err := orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
	}
	for i, o := range placed {
		if _, _, err := orders.ShipOrder(ctx, o.ID, []store.OrderStatus{store.OrderStatusPaid}, store.Shipment{
			OrderID: o.ID,
			Carrier: "Chuồn Chuồn", TrackingCode: fmt.Sprintf("TRACK-%d", i), BuyerID: o.BuyerID, SellerID: o.SellerID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	testkit.Eventually(t, brokerWait, func() bool {
		var claimed int
		if err := seed.pool.QueryRow(ctx, `SELECT count(*) FROM order_outbox_events WHERE locked_until IS NOT NULL OR attempts > 0`).Scan(&claimed); err != nil {
			t.Fatal(err)
		}
		return claimed > 0
	})
	down.cancel()
	select {
	case <-down.done:
	case <-time.After(20 * time.Second):
		t.Fatal("app did not stop")
	}

	brokers := testkit.Redpanda(t)
	waitServing(t, start(t, orderSettings(testkit.FreePort(t), seed.url, brokers)))
	unpublished := func() int {
		var n int
		if err := seed.pool.QueryRow(ctx, `SELECT count(*) FROM order_outbox_events WHERE published_at IS NULL`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	testkit.Eventually(t, brokerWait, func() bool { return unpublished() == 0 })
	testkit.Produce(t, brokers, "order.events", "end", nil)

	got := map[string][]string{}
	seen := map[string]bool{}
	want := []string{events.OrderPlacedEventType, events.OrderPaidEventType, events.OrderShippedEventType}
	for _, rec := range testkit.ReadAll(t, brokers, "order.events", 2*len(want)+1, brokerWait) {
		if string(rec.Key) == "end" {
			continue
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(rec.Value, &env); err != nil {
			t.Fatal(err)
		}
		if seen[env.GetEventId()] {
			t.Errorf("%s was published twice", env.GetType())
		}
		seen[env.GetEventId()] = true
		got[string(rec.Key)] = append(got[string(rec.Key)], env.GetType())
	}
	if len(got) != len(placed) {
		t.Errorf("record keys = %d, want the ids of the %d orders", len(got), len(placed))
	}
	for i, o := range placed {
		if !slices.Equal(got[o.ID], want) {
			t.Errorf("facts of order %d = %v, want %v", i, got[o.ID], want)
		}
	}
}
