package events_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var (
	handedOverAt = time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	promisedAt   = time.Date(2027, 1, 4, 9, 30, 0, 0, time.UTC)
)

func handedOverOrder() store.Order {
	shippedAt, promised := handedOverAt, promisedAt
	return store.Order{
		ID: "ord-1", BuyerID: "buyer-1", SellerID: "seller-1", ShopID: "shop-1",
		Status: store.OrderStatusShipped, Currency: "VND", TrackingNumber: "typed-before",
		ShippingAddress:  store.Address{Province: 2},
		ShipFromProvince: 1,
		PaymentMethod:    int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD),
		ItemsSubtotal:    500000, ShippingFee: 30000, TotalAmount: 530000,
		ShippedAt: &shippedAt, EstimatedDeliveryAt: &promised,
		UpdatedAt: handedOverAt.Add(time.Hour),
	}
}

func wantHandedOver() *orderv1.OrderShipped {
	return &orderv1.OrderShipped{
		OrderId: "ord-1", BuyerId: "buyer-1", SellerId: "seller-1", ShopId: "shop-1",
		TrackingCode: "CC1234567897", ShippedAt: timestamppb.New(handedOverAt),
		FromProvince: identityv1.Province(1), ToProvince: identityv1.Province(2),
		PaymentMethod:   paymentv1.PaymentMethod_PAYMENT_METHOD_COD,
		AmountToCollect: 530000, GoodsValue: 500000, Currency: "VND",
		PromisedAt: timestamppb.New(promisedAt),
	}
}

func TestBuildHandedOverOutboxRowFillsTheParcelFields(t *testing.T) {
	paidAt := handedOverAt.Add(-time.Hour)
	online := paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO
	cases := []struct {
		name   string
		change func(*store.Order)
		want   func(*orderv1.OrderShipped)
	}{
		{"cash on delivery collects the total", func(*store.Order) {}, func(*orderv1.OrderShipped) {}},
		{
			"an order without a method is cash on delivery",
			func(o *store.Order) { o.PaymentMethod = 0 }, func(*orderv1.OrderShipped) {},
		},
		{
			"cash already paid is not collected again",
			func(o *store.Order) { o.PaidAt = &paidAt },
			func(e *orderv1.OrderShipped) { e.AmountToCollect = 0 },
		},
		{
			"paid online collects nothing",
			func(o *store.Order) { o.PaymentMethod, o.PaidAt = int32(online), &paidAt },
			func(e *orderv1.OrderShipped) { e.PaymentMethod, e.AmountToCollect = online, 0 },
		},
		{
			"a total of zero collects nothing",
			func(o *store.Order) {
				o.PaymentMethod, o.TotalAmount = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED), 0
			},
			func(e *orderv1.OrderShipped) {
				e.PaymentMethod, e.AmountToCollect = paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED, 0
			},
		},
		{
			"the voucher of the shop lowers the goods value",
			func(o *store.Order) { o.DiscountAmount = 40000 },
			func(e *orderv1.OrderShipped) { e.GoodsValue = 460000 },
		},
		{
			"the voucher of the platform does not lower the goods value",
			func(o *store.Order) { o.DiscountAmount, o.PlatformDiscountAmount, o.XuAmount = 100000, 60000, 20000 },
			func(e *orderv1.OrderShipped) { e.GoodsValue = 460000 },
		},
		{
			"a platform share above the discount adds nothing to the goods value",
			func(o *store.Order) { o.DiscountAmount, o.PlatformDiscountAmount = 10000, 60000 },
			func(*orderv1.OrderShipped) {},
		},
		{
			"the goods value is never negative",
			func(o *store.Order) { o.DiscountAmount = 900000 },
			func(e *orderv1.OrderShipped) { e.GoodsValue = 0 },
		},
		{
			"no promised time",
			func(o *store.Order) { o.EstimatedDeliveryAt = nil },
			func(e *orderv1.OrderShipped) { e.PromisedAt = nil },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			order, want := handedOverOrder(), wantHandedOver()
			c.change(&order)
			c.want(want)

			row, err := events.BuildHandedOverOutboxRow(order, "CC1234567897")
			require.NoError(t, err)

			var ev orderv1.OrderShipped
			decodeEnvelope(t, row.Payload, &ev)
			assert.True(t, proto.Equal(want, &ev), "want %v\n got %v", want, &ev)
		})
	}
}

func TestBuildHandedOverOutboxRowSeedsTheEventFromTheOrder(t *testing.T) {
	row, err := events.BuildHandedOverOutboxRow(handedOverOrder(), "CC1234567897")
	require.NoError(t, err)
	assert.Equal(t, "ord-1", row.AggregateID)
	assert.Equal(t, "Order", row.AggregateType)
	assert.Equal(t, events.OrderShippedEventType, row.EventType)
	assert.Equal(t, events.OrderShippedEventID("ord-1"), row.EventID)

	var ev orderv1.OrderShipped
	env := decodeEnvelope(t, row.Payload, &ev)
	assert.Equal(t, row.EventID, env.GetEventId())
	assert.Equal(t, events.OrderShippedEventType, env.GetType())
	assert.True(t, handedOverAt.Equal(env.GetOccurredAt().AsTime()))

	again, err := events.BuildHandedOverOutboxRow(handedOverOrder(), "CC0000000422")
	require.NoError(t, err)
	assert.Equal(t, row.EventID, again.EventID)
}
