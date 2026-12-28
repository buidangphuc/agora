package events

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	shopChangedType = "platform.shop.v1.ShopChanged"
	shopErasedType  = "platform.shop.v1.ShopErased"
)

type ShopStore interface {
	ApplyShop(ctx context.Context, shop store.Shop) error
	ShopErased(ctx context.Context, shopID, ownerID string) error
}

type ShopConsumer struct {
	store ShopStore
}

func NewShopConsumer(store ShopStore) *ShopConsumer {
	return &ShopConsumer{store: store}
}

func (c *ShopConsumer) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return consume.Permanent(fmt.Errorf("unmarshal envelope: %w", err))
	}
	switch env.GetType() {
	case shopChangedType:
		var ev shopv1.ShopChanged
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal ShopChanged: %w", err))
		}
		status := enumtext.Of(ev.GetStatus())
		if ev.GetShopId() == "" || ev.GetOwnerId() == "" || status == "" || ev.GetVersion() < 1 {
			return consume.Permanent(errors.New("incomplete ShopChanged"))
		}
		return c.store.ApplyShop(ctx, store.Shop{
			ShopID: ev.GetShopId(), OwnerID: ev.GetOwnerId(), Status: status,
			Province: enumtext.Of(ev.GetProvince()), Version: ev.GetVersion(),
		})
	case shopErasedType:
		var ev shopv1.ShopErased
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal ShopErased: %w", err))
		}
		if ev.GetShopId() == "" || ev.GetOwnerId() == "" {
			return consume.Permanent(errors.New("incomplete ShopErased"))
		}
		return c.store.ShopErased(ctx, ev.GetShopId(), ev.GetOwnerId())
	default:
		return nil
	}
}
