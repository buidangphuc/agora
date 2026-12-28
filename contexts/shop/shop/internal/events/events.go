package events

import (
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

const (
	aggregateType = "shop"
	typePrefix    = "platform.shop.v1."
)

var idNamespace = uuid.NewSHA1(uuid.NameSpaceOID, []byte("shop.events"))

func Status(s shop.Status) shopv1.ShopStatus {
	switch s {
	case shop.StatusActive:
		return shopv1.ShopStatus_SHOP_STATUS_ACTIVE
	case shop.StatusClosed:
		return shopv1.ShopStatus_SHOP_STATUS_CLOSED
	case shop.StatusSuspended:
		return shopv1.ShopStatus_SHOP_STATUS_SUSPENDED
	}
	return shopv1.ShopStatus_SHOP_STATUS_UNSPECIFIED
}

func Changed(s shop.Shop) (outbox.Row, error) {
	return changed(s, strconv.FormatInt(s.Version, 10))
}

func Resent(s shop.Shop) (outbox.Row, error) {
	return changed(s, strconv.FormatInt(s.Version, 10)+"\x00"+uuid.NewString())
}

func changed(s shop.Shop, discriminator string) (outbox.Row, error) {
	return row("ShopChanged", s.ID, discriminator, s.UpdatedAt, &shopv1.ShopChanged{
		ShopId:    s.ID,
		OwnerId:   s.OwnerID,
		Status:    Status(s.Status()),
		Province:  s.Province,
		Version:   s.Version,
		ChangedAt: timestamppb.New(s.UpdatedAt),
	})
}

func Erased(shopID, ownerID string, at time.Time) (outbox.Row, error) {
	return row("ShopErased", shopID, "", at, &shopv1.ShopErased{
		ShopId:   shopID,
		OwnerId:  ownerID,
		ErasedAt: timestamppb.New(at),
	})
}

func row(message, shopID, discriminator string, at time.Time, payload proto.Message) (outbox.Row, error) {
	body, err := proto.Marshal(payload)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal %s: %w", message, err)
	}
	eventID := uuid.NewSHA1(idNamespace, []byte(message+"\x00"+shopID+"\x00"+discriminator)).String()
	eventType := typePrefix + message
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       eventType,
		OccurredAt: timestamppb.New(at),
		Payload:    body,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal envelope for %s: %w", message, err)
	}
	return outbox.Row{EventID: eventID, AggregateType: aggregateType, AggregateID: shopID, EventType: eventType, Payload: value}, nil
}
