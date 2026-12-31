package events_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestEveryOrderEventIsTypedAsItsPayloadMessage(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	o := store.Order{ID: "ord-1", BuyerID: "b", SellerID: "s", Currency: "VND", CreatedAt: at, UpdatedAt: at}
	ret := store.OrderReturn{
		ID: "ret-1", OrderID: "ord-1", BuyerID: "b", SellerID: "s", CreatedAt: at, UpdatedAt: at,
		Undo: &store.Undo{CashReportedAt: &at},
	}

	for _, tc := range []struct {
		message proto.Message
		build   func() (outbox.Row, error)
	}{
		{&orderv1.OrderPlaced{}, func() (outbox.Row, error) { return events.BuildPlacedOutboxRow(o) }},
		{&orderv1.OrderPaidEvent{}, func() (outbox.Row, error) { return events.BuildPaidOutboxRow(o) }},
		{&orderv1.OrderPaymentReminder{}, func() (outbox.Row, error) { return events.BuildPaymentReminderOutboxRow(o) }},
		{&orderv1.OrderShipReminder{}, func() (outbox.Row, error) { return events.BuildShipReminderOutboxRow(o) }},
		{&orderv1.OrderShipped{}, func() (outbox.Row, error) {
			return events.BuildShippedOutboxRow(store.Shipment{ID: "shp-1", OrderID: "ord-1", BuyerID: "b", SellerID: "s", CreatedAt: at})
		}},
		{&orderv1.OrderCompleted{}, func() (outbox.Row, error) { return events.BuildCompletedOutboxRow(o) }},
		{&orderv1.OrderCancelled{}, func() (outbox.Row, error) { return events.BuildCancelledOutboxRow(o) }},
		{&orderv1.OrderReturnsClosed{}, func() (outbox.Row, error) { return events.BuildReturnsClosedOutboxRow("ord-1", "s", at) }},
		{&orderv1.ReturnRequested{}, func() (outbox.Row, error) { return events.BuildReturnRequestedOutboxRow(ret, "VND") }},
		{&orderv1.ReturnSettledOutside{}, func() (outbox.Row, error) { return events.BuildReturnSettledOutsideOutboxRow(ret, "VND") }},
		{&orderv1.ReturnRefunded{}, func() (outbox.Row, error) {
			return events.BuildReturnRefundedOutboxRow(store.ReturnRefund{Return: ret, Currency: "VND", PaidAt: at})
		}},
		{&orderv1.OrderRefundRecorded{}, func() (outbox.Row, error) {
			return events.BuildOrderRefundRecordedOutboxRow(store.RecordedRefund{Order: o, Refund: store.DirectRefund{OrderID: "ord-1", RefundKey: "rpc:r", Amount: 1, RefundedAt: at}})
		}},
		{&orderv1.ListingSalesChanged{}, func() (outbox.Row, error) {
			return events.BuildListingSalesChangedOutboxRow(store.ListingSalesChange{ListingID: "lst-1", SoldCount: 3, ChangedAt: at, SourceEventID: "e"})
		}},
	} {
		want := string(tc.message.ProtoReflect().Descriptor().FullName())
		t.Run(want, func(t *testing.T) {
			row, err := tc.build()
			require.NoError(t, err)
			var env eventsv1.EventEnvelope
			require.NoError(t, proto.Unmarshal(row.Payload, &env))
			assert.Equal(t, want, env.GetType())
			assert.Equal(t, want, row.EventType)
			assert.Equal(t, row.EventID, env.GetEventId())
			require.NoError(t, proto.Unmarshal(env.GetPayload(), tc.message))
			assert.Empty(t, tc.message.ProtoReflect().GetUnknown(), "the payload has fields its message does not know")
		})
	}
}
