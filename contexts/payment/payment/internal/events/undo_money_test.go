package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheAnswersMatchTheGoldenFiles(t *testing.T) {
	const (
		booked = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
		onWay  = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	)
	for name, answer := range map[string]*paymentv1.UndoMoneyChanged{
		"booked": {UndoId: "return:r1", OrderId: "order-1", Version: 1, BookingState: booked, TransferState: onWay, CommissionBack: 4638, SellerNet: -88135},
		"refused": {
			UndoId: "return:r2", OrderId: "order-2", Version: 1, BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED,
			Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT,
		},
		"cash": {UndoId: "rpc:g3", OrderId: "order-3", Version: 2, BookingState: booked, SellerNet: 75290, CashDone: true},
		"late": {UndoId: "cancel:order-4", OrderId: "order-4", Version: 2, BookingState: booked, TransferState: onWay, LateMoney: 392000},
	} {
		t.Run(name, func(t *testing.T) {
			answer.ChangedAt = timestamppb.New(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC))
			row, err := events.BuildUndoMoneyChanged("event-"+name, answer)
			if err != nil {
				t.Fatal(err)
			}
			if row.EventID != "event-"+name || row.AggregateType != "Payment" || row.AggregateID != answer.GetOrderId() ||
				row.EventType != "platform.payment.v1.UndoMoneyChanged" {
				t.Errorf("row = %s %s %s %s", row.EventID, row.AggregateType, row.AggregateID, row.EventType)
			}
			testkit.MatchGoldenEvent(t, "testdata/undo_money_"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &paymentv1.UndoMoneyChanged{})
		})
	}
}
