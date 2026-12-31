package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func CodPlatformShareReversedEventID(returnID string) string {
	return "cod-platform-share-reversed:" + returnID
}

func BuildCodPlatformShareReversedOutboxRow(ret store.OrderReturn, _ string) (outbox.Row, error) {
	if ret.Undo == nil {
		return outbox.Row{}, fmt.Errorf("return %q has no parts", ret.ID)
	}
	eventID, reversedAt := CodPlatformShareReversedEventID(ret.ID), timestamppb.New(ret.Undo.DecidedAt.UTC())
	payload, err := proto.Marshal(&orderv1.CodPlatformShareReversed{
		ReturnId:               ret.ID,
		OrderId:                ret.OrderID,
		SellerId:               ret.SellerID,
		XuAmount:               ret.Undo.Xu,
		PlatformDiscountAmount: ret.Undo.Voucher,
		ReversedAt:             reversedAt,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal CodPlatformShareReversed: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       CodPlatformShareReversedEventType,
		OccurredAt: reversedAt,
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   ret.OrderID,
		EventType:     CodPlatformShareReversedEventType,
		Payload:       value,
	}, nil
}
