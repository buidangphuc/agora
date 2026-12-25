package app_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type pendingOrders struct {
	orderv1.UnimplementedOrderServiceServer
}

func (pendingOrders) GetOrder(_ context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	return &orderv1.GetOrderResponse{Order: &orderv1.Order{
		Id: req.GetId(), BuyerId: "buyer-1", SellerId: "seller-1", TotalAmount: 250000, Currency: "VND",
		Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
	}}, nil
}

func startPendingOrders(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(srv, pendingOrders{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

func payOrder(t *testing.T, r *running, orderID string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := paymentv1.NewPaymentServiceClient(r.conn)
	created, err := client.CreatePayment(asUser(ctx, "buyer-1"), &paymentv1.CreatePaymentRequest{OrderId: orderID})
	if err != nil {
		t.Fatalf("create payment of %s: %v", orderID, err)
	}
	id := created.GetTransaction().GetId()
	settled, err := client.ProcessMockPayment(asUser(ctx, "buyer-1"), &paymentv1.ProcessMockPaymentRequest{TransactionId: id, SimulateSuccess: true})
	if err != nil || !settled.GetSuccess() {
		t.Fatalf("settle payment of %s: %+v, %v", orderID, settled, err)
	}
	return id
}

func wantSettledRecord(t *testing.T, url string, rec *kgo.Record, orderID, paymentID string) {
	t.Helper()
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		t.Fatal(err)
	}
	var ev paymentv1.PaymentSettled
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if string(rec.Key) != orderID || env.GetType() != "platform.payment.v1.PaymentSettled" ||
		ev.GetOrderId() != orderID || ev.GetPaymentId() != paymentID || ev.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PAID {
		t.Fatalf("record key %q type %q payload %v, want the settled payment %s of %s", rec.Key, env.GetType(), &ev, paymentID, orderID)
	}
	var eventID string
	if err := dial(t, url).QueryRow(context.Background(),
		`SELECT event_id FROM payment_outbox_events WHERE aggregate_id = $1`, orderID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if env.GetEventId() != eventID {
		t.Fatalf("record event id %q, want the outbox row's %q", env.GetEventId(), eventID)
	}
}

func TestASettledPaymentReachesThePaymentTopicOnceAlsoAfterABrokerOutage(t *testing.T) {
	url := migratedURL(t)
	broker := testkit.RestartableRedpanda(t)
	s := paySettings(testkit.FreePort(t), url, broker.Brokers)
	s.MockData.Adapters = "payment-provider"
	s.Upstream.OrderAddr = startPendingOrders(t)
	r := start(t, s)
	waitServing(t, r)

	first := payOrder(t, r, "order-1")
	before := testkit.ReadAll(t, broker.Brokers, s.Events.PaymentTopic, 1, 60*time.Second)
	wantSettledRecord(t, url, before[0], "order-1", first)

	broker.Stop(t)
	second := payOrder(t, r, "order-2")
	broker.Start(t)
	after := testkit.ReadAll(t, broker.Brokers, s.Events.PaymentTopic, 2, 90*time.Second)
	wantSettledRecord(t, url, after[0], "order-1", first)
	wantSettledRecord(t, url, after[1], "order-2", second)
}
