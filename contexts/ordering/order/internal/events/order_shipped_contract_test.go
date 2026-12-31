package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTheHandOverMatchesTheGoldenFile(t *testing.T) {
	shippedAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	promised := shippedAt.Add(96 * time.Hour)
	handedOver := func() store.Order {
		o := goldenOrder()
		o.ShopID, o.ShipFromProvince, o.ShippingAddress.Province = "shop-1", 1, 4
		o.Status, o.ShippedAt, o.EstimatedDeliveryAt = store.OrderStatusShipped, &shippedAt, &promised
		return o
	}
	cod := handedOver()
	cod.PaymentMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)
	paid := handedOver()
	paid.ID, paid.PaidAt = "order-2", &shippedAt
	paid.PaymentMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO)

	for name, c := range map[string]struct {
		order store.Order
		code  string
	}{
		"order_shipped_cod":  {cod, "CC1234567897"},
		"order_shipped_paid": {paid, "CC0000000422"},
	} {
		t.Run(name, func(t *testing.T) {
			row, err := events.BuildHandedOverOutboxRow(c.order, c.code)
			if err != nil {
				t.Fatal(err)
			}
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.OrderShipped{})
		})
	}
}
