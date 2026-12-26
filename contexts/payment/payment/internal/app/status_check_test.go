package app_test

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type oneCheckout struct {
	pendingOrders
}

func (c oneCheckout) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	res, err := c.pendingOrders.GetOrder(ctx, req)
	res.GetOrder().CheckoutId = "checkout-1"
	return res, err
}

func TestTheRunningServiceFindsALostCallbackByItsStatusCheck(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	orders := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(orders, oneCheckout{})
	go func() { _ = orders.Serve(lis) }()
	t.Cleanup(orders.Stop)

	s := paySettings(testkit.FreePort(t), migratedURL(t), deadBroker)
	s.MockData.Adapters = "payment-provider"
	s.Upstream.OrderAddr = lis.Addr().String()
	s.Provider.SweepInterval = 200 * time.Millisecond
	s.Provider.CheckAfter = time.Second
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	buyer := asUser(ctx, "buyer-1")
	client := paymentv1.NewPaymentServiceClient(r.conn)
	started, err := client.StartPayment(buyer, &paymentv1.StartPaymentRequest{OrderIds: []string{"order-1", "order-2"}})
	if err != nil {
		t.Fatalf("start the payment: %v", err)
	}
	if _, err := client.CompleteMockPayment(buyer, &paymentv1.CompleteMockPaymentRequest{
		AttemptId: started.GetAttempt().GetId(), Outcome: paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_CALLBACK_LOST,
	}); err != nil {
		t.Fatalf("pay and lose the callback: %v", err)
	}

	for _, orderID := range []string{"order-1", "order-2"} {
		testkit.Eventually(t, 15*time.Second, func() bool {
			got, err := client.GetPayment(buyer, &paymentv1.GetPaymentRequest{OrderId: orderID})
			return err == nil && got.GetTransaction().GetStatus() == paymentv1.PaymentStatus_PAYMENT_STATUS_PAID
		})
	}
}
