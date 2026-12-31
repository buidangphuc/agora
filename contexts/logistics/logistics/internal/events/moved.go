package events

import (
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

const (
	aggregateType   = "order"
	ParcelMovedType = "platform.logistics.v1.ParcelMoved"
)

var idNamespace = uuid.NewSHA1(uuid.NameSpaceOID, []byte("logistics.events"))

func Moved(p parcel.Parcel, reason parcel.Reason) (outbox.Row, error) {
	direction, _ := enumtext.Parse[logisticsv1.ParcelDirection](string(p.Direction))
	state, _ := enumtext.Parse[logisticsv1.ParcelState](string(p.State))
	wire, _ := enumtext.Parse[logisticsv1.ParcelReason](string(reason))
	payload, err := proto.Marshal(&logisticsv1.ParcelMoved{
		Code: p.Code, Direction: direction, OrderId: p.OrderID, ReturnId: p.ReturnID,
		BuyerId: p.BuyerID, SellerId: p.SellerID, State: state, Version: p.Version, Reason: wire,
		Attempts: p.Attempts, AmountToCollect: p.AmountToCollect, Currency: p.Currency,
		OccurredAt: timestamppb.New(p.LastMovedAt),
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal ParcelMoved: %w", err)
	}
	eventID := uuid.NewSHA1(idNamespace, []byte(p.Code+"\x00"+strconv.FormatInt(p.Version, 10))).String()
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: eventID, Type: ParcelMovedType, OccurredAt: timestamppb.New(p.LastMovedAt), Payload: payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal envelope: %w", err)
	}
	return outbox.Row{EventID: eventID, AggregateType: aggregateType, AggregateID: p.OrderID, EventType: ParcelMovedType, Payload: value}, nil
}
