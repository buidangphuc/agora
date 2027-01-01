package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	parcelMovedType    = "platform.logistics.v1.ParcelMoved"
	parcelConsumerName = "order.logistics"
	parcelRounds       = 3
	parcelAttemptTime  = 30 * time.Second
)

type ParcelOrders interface {
	GetOrder(ctx context.Context, id string) (store.Order, error)
	MarkDelivered(ctx context.Context, orderID, code string, at time.Time) (bool, error)
}

type ParcelEnder interface {
	EndByParcel(ctx context.Context, orderID, code string, reason orderv1.CancelReason) error
}

type ParcelHandler struct {
	orders  ParcelOrders
	ends    ParcelEnder
	db      DB
	logger  *slog.Logger
	refused metric.Int64Counter
	waiting atomic.Int64
}

func NewParcelHandler(orders ParcelOrders, ends ParcelEnder, db DB, logger *slog.Logger) *ParcelHandler {
	if logger == nil {
		logger = slog.Default()
	}
	refused, err := otel.Meter("order/parcels").Int64Counter("order.parcel_events_refused",
		metric.WithDescription("Parcel events that were refused for good and left their order behind"))
	if err != nil {
		otel.Handle(err)
	}
	return &ParcelHandler{orders: orders, ends: ends, db: db, logger: logger, refused: refused}
}

func (h *ParcelHandler) ReportRefusals(ctx context.Context) {
	h.refused.Add(ctx, 0)
}

func (h *ParcelHandler) RegisterMetrics(meter metric.Meter) (metric.Registration, error) {
	age, err := meter.Float64ObservableGauge("order.parcel_event_age", metric.WithUnit("s"),
		metric.WithDescription("Age of the parcel event that fails now, 0 when none does"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		var seconds float64
		if since := h.waiting.Load(); since != 0 {
			seconds = time.Since(time.Unix(0, since)).Seconds()
		}
		o.ObserveFloat64(age, seconds)
		return nil
	}, age)
}

type parcelEvent struct {
	eventID string
	moved   logisticsv1.ParcelMoved
}

func (h *ParcelHandler) Handle(ctx context.Context, rec consume.Record) error {
	defer func() {
		if v := recover(); v != nil {
			h.waiting.Store(0)
			h.refused.Add(ctx, 1)
			panic(v)
		}
	}()
	var ev parcelEvent
	attempt, cancel := context.WithTimeout(ctx, parcelAttemptTime)
	defer cancel()
	err := h.hear(attempt, rec, &ev)
	if err == nil {
		h.waiting.Store(0)
		return nil
	}
	if !refusedForGood(err) {
		h.waiting.Store(rec.Timestamp.UnixNano())
		return err
	}
	h.waiting.Store(0)
	h.refused.Add(ctx, 1)
	h.logger.ErrorContext(ctx, "parcel event refused", "order_id", ev.moved.GetOrderId(), "event_id", ev.eventID,
		"state", ev.moved.GetState().String(), "err", err)
	if errors.Is(err, ErrPermanent) {
		return err
	}
	return permanent("%w", err)
}

func refusedForGood(err error) bool {
	if errors.Is(err, ErrPermanent) || errors.Is(err, store.ErrUndoImpossible) {
		return true
	}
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

func (h *ParcelHandler) hear(ctx context.Context, rec consume.Record, ev *parcelEvent) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	if env.GetType() != parcelMovedType {
		return nil
	}
	ev.eventID = env.GetEventId()
	if ev.eventID == "" {
		return permanent("envelope missing event_id")
	}
	m := &ev.moved
	if err := proto.Unmarshal(env.GetPayload(), m); err != nil {
		return permanent("unmarshal ParcelMoved: %v", err)
	}
	if m.GetDirection() != logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER {
		return nil
	}
	if !h.final(ctx, m) {
		return nil
	}
	if m.GetOrderId() == "" || m.GetCode() == "" {
		return permanent("ParcelMoved missing order_id or code")
	}
	if m.GetState() == logisticsv1.ParcelState_PARCEL_STATE_DELIVERED && m.GetOccurredAt() == nil {
		return permanent("delivered ParcelMoved missing occurred_at")
	}
	already, err := dedupe.Processed(ctx, h.db, parcelConsumerName, ev.eventID)
	if err != nil {
		return err
	}
	if already {
		return nil
	}
	if err := h.apply(ctx, m); err != nil {
		return err
	}
	if _, err := dedupe.Seen(ctx, h.db, parcelConsumerName, ev.eventID); err != nil {
		return err
	}
	return nil
}

func (h *ParcelHandler) final(ctx context.Context, m *logisticsv1.ParcelMoved) bool {
	if m.GetState() == logisticsv1.ParcelState_PARCEL_STATE_DELIVERED {
		return true
	}
	if _, ends := endReason(m.GetState()); ends {
		return true
	}
	if _, known := logisticsv1.ParcelState_name[int32(m.GetState())]; !known || m.GetState() == logisticsv1.ParcelState_PARCEL_STATE_UNSPECIFIED {
		h.logger.WarnContext(ctx, "parcel event with an unknown state", "order_id", m.GetOrderId(), "state", int32(m.GetState()))
	}
	return false
}

func endReason(state logisticsv1.ParcelState) (orderv1.CancelReason, bool) {
	switch state {
	case logisticsv1.ParcelState_PARCEL_STATE_RETURNED:
		return orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED, true
	case logisticsv1.ParcelState_PARCEL_STATE_CANCELLED:
		return orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED, true
	case logisticsv1.ParcelState_PARCEL_STATE_LOST:
		return orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST, true
	case logisticsv1.ParcelState_PARCEL_STATE_DAMAGED:
		return orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED, true
	}
	return orderv1.CancelReason_CANCEL_REASON_UNSPECIFIED, false
}

func (h *ParcelHandler) apply(ctx context.Context, m *logisticsv1.ParcelMoved) error {
	id := m.GetOrderId()
	for range parcelRounds {
		o, err := h.orders.GetOrder(ctx, id)
		if errors.Is(err, store.ErrOrderNotFound) {
			return permanent("order %q not found", id)
		}
		if err != nil {
			return fmt.Errorf("get order %q: %w", id, err)
		}
		if o.TrackingNumber != m.GetCode() {
			return permanent("order %q has another tracking code than the parcel", id)
		}
		done, err := h.move(ctx, o, m)
		switch {
		case errors.Is(err, order.ErrInvalidStatus):
		case errors.Is(err, store.ErrOrderNotFound):
			return permanent("order %q not found", id)
		case err != nil:
			return fmt.Errorf("move order %q: %w", id, err)
		case done:
			return nil
		}
	}
	return permanent("order %q kept changing", id)
}

func (h *ParcelHandler) move(ctx context.Context, o store.Order, m *logisticsv1.ParcelMoved) (bool, error) {
	reason, ends := endReason(m.GetState())
	switch {
	case !ends && (o.Status == store.OrderStatusShipped || o.Status == store.OrderStatusCompleted):
		if o.DeliveredAt != nil {
			return true, nil
		}
		return h.orders.MarkDelivered(ctx, o.ID, m.GetCode(), m.GetOccurredAt().AsTime())
	case ends && o.Status == store.OrderStatusShipped && o.DeliveredAt == nil:
		err := h.ends.EndByParcel(ctx, o.ID, m.GetCode(), reason)
		return err == nil, err
	case ends && o.Status == store.OrderStatusCancelled && o.CancelReason == int32(reason):
		return true, nil
	}
	return false, permanent("a parcel in state %s does not fit order %q in status %d", m.GetState(), o.ID, int32(o.Status))
}
