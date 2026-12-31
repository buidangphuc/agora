package settlement_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheBreakdownCreditNeedsAllFourConsistentFields(t *testing.T) {
	const plainCredit = "credit o1 s1 1000"
	cases := map[string]struct {
		fields breakdown
		call   string
	}{
		"items absent":    {breakdown{shipping: amt(30), shop: amt(20), platform: amt(10)}, plainCredit},
		"shipping absent": {breakdown{items: amt(100), shop: amt(20), platform: amt(10)}, plainCredit},
		"shop absent":     {breakdown{items: amt(100), shipping: amt(30), platform: amt(10)}, plainCredit},
		"platform absent": {breakdown{items: amt(100), shipping: amt(30), shop: amt(20)}, plainCredit},
		"all present": {
			breakdown{items: amt(100), shipping: amt(30), shop: amt(20), platform: amt(10)},
			"breakdown o1 s1 1000 items=100 shipping=30 shop=20 platform=10",
		},
		"zero is a present value": {
			breakdown{items: amt(100), shipping: amt(0), shop: amt(0), platform: amt(0)},
			"breakdown o1 s1 1000 items=100 shipping=0 shop=0 platform=0",
		},
		"shop discount equal to the subtotal": {
			breakdown{items: amt(100), shipping: amt(0), shop: amt(100), platform: amt(0)},
			"breakdown o1 s1 1000 items=100 shipping=0 shop=100 platform=0",
		},
		"shop discount above the subtotal": {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(101), platform: amt(0)}},
		"negative shop discount":           {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(-1), platform: amt(0)}},
		"negative items":                   {fields: breakdown{items: amt(-1), shipping: amt(0), shop: amt(0), platform: amt(0)}},
		"negative shipping":                {fields: breakdown{items: amt(100), shipping: amt(-1), shop: amt(0), platform: amt(0)}},
		"negative platform discount":       {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(0), platform: amt(-1)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			a := &scriptedApplier{}
			record := toRecord(paidBreakdownRecord(t, "o1", 1000, tc.fields, "s1"))
			err := settlement.NewHandler(a, quiet).Handle(context.Background(), record)
			if tc.call == "" {
				wantCalls(t, a)
				if !isPermanent(err) {
					t.Fatalf("error %v, want a permanent one", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantCalls(t, a, tc.call)
		})
	}
}

func TestAnEventWithoutItsIdentityOrOneSellerIsPermanentAndMovesNoMoney(t *testing.T) {
	paid := &orderv1.OrderPaidEvent{OrderId: "o1", TotalAmount: 1000, Items: []*orderv1.OrderLineItemFact{{SellerId: "s1"}}}
	cancelled := &orderv1.UndoDecided{UndoId: "cancel:o1", OrderId: "o1", SellerId: "s1"}
	returned := &orderv1.UndoDecided{UndoId: "return:r1", OrderId: "o1", SellerId: "s1", ReturnId: "r1"}
	cases := map[string]rec{
		"a line without a seller after a valid one":  paidRecord(t, "o1", 1000, "s1", ""),
		"a line without a seller before a valid one": paidRecord(t, "o1", 1000, "", "s1"),
		"two sellers":                paidRecord(t, "o1", 1000, "s1", "s2"),
		"no line items":              paidRecord(t, "o1", 1000),
		"paid without an order":      paidRecord(t, "", 1000, "s1"),
		"paid without an event id":   {Value: envelope(t, settlement.OrderPaidEventType, "", paid)},
		"cancel without an event id": {Value: envelope(t, settlement.UndoDecidedEventType, "", cancelled)},
		"return without an event id": {Value: envelope(t, settlement.UndoDecidedEventType, "", returned)},
		"undecodable cancel": {Value: mustMarshal(t, &eventsv1.EventEnvelope{
			EventId: "e1", Type: settlement.UndoDecidedEventType, Payload: []byte{0xff},
		})},
	}
	for name, record := range cases {
		t.Run(name, func(t *testing.T) {
			a := &scriptedApplier{}
			err := settlement.NewHandler(a, quiet).Handle(context.Background(), toRecord(record))
			wantCalls(t, a)
			if !isPermanent(err) {
				t.Fatalf("error %v, want a permanent one", err)
			}
		})
	}
}

func TestSeveralLinesOfOneSellerAreOneCredit(t *testing.T) {
	a := &scriptedApplier{}
	if err := settlement.NewHandler(a, quiet).Handle(context.Background(), toRecord(paidRecord(t, "o1", 1000, "s1", "s1"))); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, a, "credit o1 s1 1000")
}

func TestOtherOrderEventsAndCancelOriginsAreIgnored(t *testing.T) {
	cases := map[string]rec{
		"cancel of a paid order":            orderCancelledRecord(t, "o1", stPaid, 1000),
		"cancel of an unpaid order":         orderCancelledRecord(t, "o1", stPending, 1000),
		"cancel of a shipped order":         orderCancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_SHIPPED, 1000),
		"cancel of a completed order":       orderCancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_COMPLETED, 1000),
		"cancel without a previous status":  orderCancelledRecord(t, "o1", orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED, 1000),
		"order shipped without an event id": {Value: envelope(t, "platform.order.v1.OrderShipped", "", &orderv1.OrderShipped{OrderId: "o1"})},
	}
	for name, record := range cases {
		t.Run(name, func(t *testing.T) {
			a := &scriptedApplier{}
			if err := settlement.NewHandler(a, quiet).Handle(context.Background(), toRecord(record)); err != nil {
				t.Fatal(err)
			}
			wantCalls(t, a)
		})
	}
}
