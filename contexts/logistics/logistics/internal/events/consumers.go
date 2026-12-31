package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

const (
	orderShippedType = "platform.order.v1.OrderShipped"
	userErasedType   = "platform.identity.v1.UserErased"
)

type ParcelCreator interface {
	Create(ctx context.Context, eventID string, p parcel.Parcel) (bool, error)
}

type Eraser interface {
	Erase(ctx context.Context, eventID, userID string) error
}

func unreadable(format string, args ...any) error {
	return consume.Permanent(fmt.Errorf("logistics: "+format, args...))
}

func envelope(rec consume.Record, want string, payload proto.Message) (string, bool, error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return "", false, unreadable("unmarshal envelope: %w", err)
	}
	if env.GetType() != want {
		return "", false, nil
	}
	if err := proto.Unmarshal(env.GetPayload(), payload); err != nil {
		return "", false, unreadable("unmarshal %s: %w", want, err)
	}
	if env.GetEventId() == "" || strings.ContainsRune(env.GetEventId(), 0) {
		return "", false, unreadable("missing or malformed event id")
	}
	return env.GetEventId(), true, nil
}

func clean(values ...string) bool {
	for _, v := range values {
		if v == "" || strings.ContainsRune(v, 0) {
			return false
		}
	}
	return true
}

func withoutParcelFields(ev *orderv1.OrderShipped) bool {
	return ev.GetShopId() == "" && ev.GetFromProvince() == 0 && ev.GetToProvince() == 0 && ev.GetPaymentMethod() == 0 &&
		ev.GetAmountToCollect() == 0 && ev.GetGoodsValue() == 0 && ev.GetCurrency() == "" && ev.GetPromisedAt() == nil
}

func refusedByDatabase(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || len(pgErr.Code) < 2 {
		return false
	}
	switch pgErr.Code[:2] {
	case "22", "23", "54":
		return true
	}
	return false
}

type OrderConsumer struct {
	parcels ParcelCreator
	logger  *slog.Logger
	refused metric.Int64Counter
}

func NewOrderConsumer(parcels ParcelCreator, logger *slog.Logger) *OrderConsumer {
	refused, err := otel.Meter("logistics/events").Int64Counter("logistics.parcel_events_refused",
		metric.WithDescription("Shipped orders that were refused for good and have no parcel"))
	if err != nil {
		otel.Handle(err)
	}
	return &OrderConsumer{parcels: parcels, logger: logger, refused: refused}
}

func (c *OrderConsumer) ReportRefusals(ctx context.Context) {
	c.refused.Add(ctx, 0)
}

func (c *OrderConsumer) refuse(ctx context.Context, err error) error {
	c.refused.Add(ctx, 1)
	return consume.Permanent(err)
}

func (c *OrderConsumer) Handle(ctx context.Context, rec consume.Record) error {
	defer func() {
		if v := recover(); v != nil {
			c.refused.Add(ctx, 1)
			panic(v)
		}
	}()
	var ev orderv1.OrderShipped
	eventID, ok, err := envelope(rec, orderShippedType, &ev)
	if err != nil {
		return c.refuse(ctx, err)
	}
	if !ok {
		return nil
	}
	if withoutParcelFields(&ev) {
		c.logger.InfoContext(ctx, "shipped order skipped: no parcel fields", "order_id", ev.GetOrderId(), "event_id", eventID)
		return nil
	}
	if !clean(ev.GetOrderId(), ev.GetBuyerId(), ev.GetSellerId(), ev.GetShopId(), ev.GetTrackingCode(), ev.GetCurrency()) ||
		ev.GetFromProvince() == 0 || ev.GetToProvince() == 0 || ev.GetAmountToCollect() < 0 || ev.GetGoodsValue() < 0 {
		return c.refuse(ctx, unreadable("missing or malformed OrderShipped fields"))
	}
	p := parcel.Parcel{
		Code: ev.GetTrackingCode(), Direction: parcel.ToBuyer, OrderID: ev.GetOrderId(),
		BuyerID: ev.GetBuyerId(), SellerID: ev.GetSellerId(), ShopID: ev.GetShopId(),
		FromProvince: int32(ev.GetFromProvince()), ToProvince: int32(ev.GetToProvince()),
		AmountToCollect: ev.GetAmountToCollect(), GoodsValue: ev.GetGoodsValue(), Currency: ev.GetCurrency(),
	}
	if ev.GetPromisedAt() != nil {
		at := ev.GetPromisedAt().AsTime()
		p.PromisedAt = &at
	}
	_, err = c.parcels.Create(ctx, eventID, p)
	if errors.Is(err, parcel.ErrCodeTaken) || refusedByDatabase(err) {
		return c.refuse(ctx, err)
	}
	return err
}

type ErasureConsumer struct{ store Eraser }

func NewErasureConsumer(store Eraser) *ErasureConsumer { return &ErasureConsumer{store: store} }

func (c *ErasureConsumer) Handle(ctx context.Context, rec consume.Record) error {
	var ev identityv1.UserErased
	eventID, ok, err := envelope(rec, userErasedType, &ev)
	if err != nil || !ok {
		return err
	}
	if !clean(ev.GetUserId()) {
		return unreadable("missing or malformed user id")
	}
	return c.store.Erase(ctx, eventID, ev.GetUserId())
}
