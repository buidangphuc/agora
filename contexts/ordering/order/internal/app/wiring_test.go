package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type appSeed struct {
	url     string
	pool    *pgxpool.Pool
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
}

func newAppSeed(t *testing.T) appSeed {
	t.Helper()
	url := migratedURL(t)
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ob, err := outbox.NewStore(pool, "order_outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	return appSeed{
		url:  url,
		pool: pool,
		orders: store.NewPostgresOrderRepository(pool, ob,
			store.WithPaidOutbox(events.BuildPaidOutboxRow),
			store.WithShippedOutbox(events.BuildShippedOutboxRow),
			store.WithListingSalesOutbox(events.BuildListingSalesChangedOutboxRow)),
		returns: store.NewPostgresReturnRepository(pool, ob),
	}
}

func (s appSeed) order(t *testing.T, qty int32, path ...store.OrderStatus) store.Order {
	t.Helper()
	ctx := context.Background()
	o, err := s.orders.CreateOrder(ctx, store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 500000, Currency: "VND",
		ShopID: "shop_s", ShipFromProvince: 1, ShippingAddress: store.Address{Province: 2},
		Items: []store.OrderItem{{ListingID: "L", VariantID: "v", Quantity: qty, UnitPrice: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	from := store.OrderStatusPending
	for _, to := range path {
		code := ""
		if to == store.OrderStatusShipped {
			code = "TRK-" + o.ID
		}
		if o, err = s.orders.UpdateOrderStatusFrom(ctx, o.ID, to, []store.OrderStatus{from}, code); err != nil {
			t.Fatalf("move to %v: %v", to, err)
		}
		from = to
	}
	return o
}

func (s appSeed) deliveredOrder(t *testing.T, qty int32, path ...store.OrderStatus) store.Order {
	t.Helper()
	o := s.order(t, qty, path...)
	if marked, err := s.orders.MarkDelivered(context.Background(), o.ID, o.TrackingNumber, time.Now()); err != nil || !marked {
		t.Fatalf("deliver order %s: %v, %v", o.ID, marked, err)
	}
	return o
}

func (s appSeed) outboxPayloads(t *testing.T, aggregateID, typeSuffix string) [][]byte {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `SELECT payload FROM order_outbox_events
		WHERE aggregate_id = $1 AND event_type LIKE '%' || $2 ORDER BY created_at, event_id`, aggregateID, typeSuffix)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var p []byte
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func userContext(t *testing.T, id string) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return metadata.AppendToOutgoingContext(ctx, "x-principal-id", id, "x-principal-type", "user",
		"x-principal-scopes", "order.read,order.write")
}

func startSweeping(t *testing.T, url string, configure func(*config.Settings)) *running {
	t.Helper()
	s := orderSettings(testkit.FreePort(t), url, deadBroker)
	s.Lifecycle.SweepInterval = "1s"
	configure(&s)
	r := start(t, s)
	waitServing(t, r)
	return r
}

func TestRunRefundingAReturnPublishesTheReducedSoldCount(t *testing.T) {
	seed := newAppSeed(t)
	seed.order(t, 3, store.OrderStatusPaid)
	second := seed.order(t, 2, store.OrderStatusPaid)
	ctx := context.Background()
	ret, err := seed.returns.CreateReturn(ctx, store.OrderReturn{
		OrderID: second.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", RefundAmount: 500000, Status: store.ReturnStatusPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	r := startSweeping(t, seed.url, func(*config.Settings) {})

	_, err = orderv1.NewOrderServiceClient(r.conn).DecideReturn(userContext(t, "s"),
		&orderv1.DecideReturnRequest{ReturnId: ret.ID, Decision: orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW})
	if err != nil {
		t.Fatalf("refund the return: %v", err)
	}

	var sold []int64
	for _, p := range seed.outboxPayloads(t, "L", "ListingSalesChanged") {
		var env eventsv1.EventEnvelope
		var ev orderv1.ListingSalesChanged
		if err := proto.Unmarshal(p, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		sold = append(sold, ev.GetSoldCount())
	}
	if !slices.Equal(sold, []int64{3, 5, 3}) {
		t.Fatalf("ListingSalesChanged = %v, want [3 5 3]", sold)
	}
}

func TestAClosedClaimIsAnnouncedByTheRunningService(t *testing.T) {
	seed := newAppSeed(t)
	o := seed.order(t, 1, store.OrderStatusPaid)
	ret, err := seed.returns.CreateReturn(context.Background(), store.OrderReturn{
		OrderID: o.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", RefundAmount: 100000, Status: store.ReturnStatusPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	r := startSweeping(t, seed.url, func(*config.Settings) {})

	if _, err := orderv1.NewOrderServiceClient(r.conn).CancelOrder(userContext(t, "b"), &orderv1.CancelOrderRequest{Id: o.ID}); err != nil {
		t.Fatalf("cancel the order: %v", err)
	}

	rows := seed.outboxPayloads(t, o.ID, "ReturnChanged")
	if len(rows) != 1 {
		t.Fatalf("ReturnChanged rows = %d, want 1", len(rows))
	}
	var env eventsv1.EventEnvelope
	var ev orderv1.ReturnChanged
	if err := proto.Unmarshal(rows[0], &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.GetReturnId() != ret.ID || ev.GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_CLOSED {
		t.Errorf("ReturnChanged = %v, want return %s CLOSED", &ev, ret.ID)
	}
}

func TestRunSweepApprovesAReturnLeftUnansweredPastTheWindow(t *testing.T) {
	seed := newAppSeed(t)
	o := seed.deliveredOrder(t, 1, store.OrderStatusPaid, store.OrderStatusShipped)
	r := startSweeping(t, seed.url, func(s *config.Settings) { s.Lifecycle.ReturnAutoApproveAfter = "1s" })
	client := orderv1.NewOrderServiceClient(r.conn)

	created, err := client.CreateReturnRequest(userContext(t, "b"),
		&orderv1.CreateReturnRequestRequest{OrderId: o.ID, Reason: "damaged", RefundAmount: 100000})
	if err != nil {
		t.Fatalf("request a return: %v", err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool {
		got, err := client.GetReturnRequest(userContext(t, "b"),
			&orderv1.GetReturnRequestRequest{Id: created.GetReturnRequest().GetId()})
		return err == nil && got.GetReturnRequest().GetStatus() == orderv1.ReturnStatus_RETURN_STATUS_APPROVED
	})
}

func TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline(t *testing.T) {
	seed := newAppSeed(t)
	o := seed.deliveredOrder(t, 1, store.OrderStatusPaid, store.OrderStatusShipped)
	r := startSweeping(t, seed.url, func(s *config.Settings) { s.Lifecycle.ReturnAutoRefundAfter = "1s" })
	client := orderv1.NewOrderServiceClient(r.conn)

	created, err := client.CreateReturnRequest(userContext(t, "b"),
		&orderv1.CreateReturnRequestRequest{OrderId: o.ID, Reason: "damaged", RefundAmount: 100000})
	if err != nil {
		t.Fatalf("request a return: %v", err)
	}
	id := created.GetReturnRequest().GetId()
	if _, err := client.DecideReturn(userContext(t, "s"),
		&orderv1.DecideReturnRequest{ReturnId: id, Decision: orderv1.ReturnDecision_RETURN_DECISION_APPROVE}); err != nil {
		t.Fatalf("approve the return: %v", err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool {
		got, err := client.GetReturnRequest(userContext(t, "b"), &orderv1.GetReturnRequestRequest{Id: id})
		return err == nil && got.GetReturnRequest().GetStatus() == orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED
	})
	if n := len(seed.outboxPayloads(t, o.ID, "UndoDecided")); n != 1 {
		t.Fatalf("UndoDecided rows = %d, want 1", n)
	}
}

func TestRunSweepEmitsOnePaymentReminderInsideTheConfiguredWindow(t *testing.T) {
	seed := newAppSeed(t)
	due := time.Now().Add(4 * time.Hour)
	o, err := seed.orders.CreateOrder(context.Background(), store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 100000, Currency: "VND", PaymentDueAt: &due,
		Items: []store.OrderItem{{ListingID: "L", VariantID: "v", Quantity: 1, UnitPrice: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	startSweeping(t, seed.url, func(s *config.Settings) { s.Lifecycle.PaymentReminderBefore = "5h" })

	testkit.Eventually(t, 10*time.Second, func() bool {
		return len(seed.outboxPayloads(t, o.ID, "OrderPaymentReminder")) > 0
	})
	time.Sleep(2500 * time.Millisecond)
	if n := len(seed.outboxPayloads(t, o.ID, "OrderPaymentReminder")); n != 1 {
		t.Fatalf("payment reminders = %d, want 1", n)
	}
}

func TestRunSweepRemindsTheSellerOfALateOrderOnce(t *testing.T) {
	seed := newAppSeed(t)
	late := seed.order(t, 1, store.OrderStatusPaid)
	if _, err := seed.pool.Exec(context.Background(), `UPDATE orders SET ship_by = now() - interval '1 minute' WHERE id = $1`, late.ID); err != nil {
		t.Fatal(err)
	}
	startSweeping(t, seed.url, func(*config.Settings) {})

	testkit.Eventually(t, 10*time.Second, func() bool {
		return len(seed.outboxPayloads(t, late.ID, "OrderShipReminder")) > 0
	})
	time.Sleep(2500 * time.Millisecond)
	if n := len(seed.outboxPayloads(t, late.ID, "OrderShipReminder")); n != 1 {
		t.Fatalf("ship reminders = %d, want 1", n)
	}
}

func TestRunCancelsTheUnshippedOrderOfASellerBannedOnTheIdentityTopic(t *testing.T) {
	seed := newAppSeed(t)
	paid := seed.order(t, 1, store.OrderStatusPaid)
	shipped := seed.order(t, 1, store.OrderStatusPaid, store.OrderStatusShipped)
	brokers := testkit.Redpanda(t)
	startSweeping(t, seed.url, func(s *config.Settings) { s.Kafka.Brokers = brokers })

	payload, err := proto.Marshal(&identityv1.UserStatusChanged{
		UserId: "s", Status: identityv1.UserStatus_USER_STATUS_BANNED, ChangedAt: timestamppb.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e-1", Type: "platform.identity.v1.UserStatusChanged", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	testkit.Produce(t, brokers, "identity.events", "s", value)

	status := func(id string) store.OrderStatus {
		o, err := seed.orders.GetOrder(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return o.Status
	}
	testkit.Eventually(t, 60*time.Second, func() bool { return status(paid.ID) == store.OrderStatusCancelled })
	if n := len(seed.outboxPayloads(t, paid.ID, "OrderCancelled")); n != 1 {
		t.Fatalf("OrderCancelled rows = %d, want 1", n)
	}
	if got := status(shipped.ID); got != store.OrderStatusShipped {
		t.Fatalf("the shipped order is %v, want Shipped", got)
	}
}
