package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

var ErrPermanent = errors.New("permanent consumer error")

func permanent(format string, args ...any) error {
	return consume.Permanent(fmt.Errorf("%w: "+format, append([]any{ErrPermanent}, args...)...))
}

const (
	paymentSettledType  = "platform.payment.v1.PaymentSettled"
	undoMoneyType       = "platform.payment.v1.UndoMoneyChanged"
	paymentConsumerName = "order.payment"
)

var dedupe consume.Dedupe

type DB interface {
	consume.Querier
	consume.Executor
}

type OrderStore interface {
	GetOrder(ctx context.Context, id string) (store.Order, error)
	UpdateOrderStatusFrom(ctx context.Context, id string, to store.OrderStatus, allowedFrom []store.OrderStatus, trackingNumber string, opts ...store.StatusOption) (store.Order, error)
	ClearVoucherSettleState(ctx context.Context, id string, expected int32) (bool, error)
	ApplyUndoAnswer(ctx context.Context, a store.UndoAnswer, now time.Time) (bool, error)
}

type VoucherCommitter interface {
	CommitReservation(ctx context.Context, in *promotionv1.CommitReservationRequest, opts ...grpc.CallOption) (*promotionv1.CommitReservationResponse, error)
}

type PaymentHandler struct {
	orders OrderStore
	db     DB
	promo  VoucherCommitter
	logger *slog.Logger
}

type PaymentHandlerOption func(*PaymentHandler)

func WithVoucherCommitter(vc VoucherCommitter) PaymentHandlerOption {
	return func(h *PaymentHandler) {
		if vc != nil {
			h.promo = vc
		}
	}
}

func NewPaymentHandler(orders OrderStore, db DB, logger *slog.Logger, opts ...PaymentHandlerOption) *PaymentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	h := &PaymentHandler{orders: orders, db: db, logger: logger}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func (h *PaymentHandler) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	if env.GetType() == undoMoneyType {
		return h.applyAnswer(ctx, env.GetPayload())
	}
	if env.GetType() != paymentSettledType {
		return nil
	}
	if env.GetEventId() == "" {
		return permanent("envelope missing event_id")
	}
	already, err := dedupe.Processed(ctx, h.db, paymentConsumerName, env.GetEventId())
	if err != nil {
		return err
	}
	if already {
		return nil
	}
	if err := h.applySettled(ctx, env.GetPayload()); err != nil {
		return err
	}
	if _, err := dedupe.Seen(ctx, h.db, paymentConsumerName, env.GetEventId()); err != nil {
		return err
	}
	return nil
}

func (h *PaymentHandler) applyAnswer(ctx context.Context, payload []byte) error {
	var m paymentv1.UndoMoneyChanged
	if err := proto.Unmarshal(payload, &m); err != nil {
		return permanent("unmarshal UndoMoneyChanged: %v", err)
	}
	if m.GetUndoId() == "" || m.GetOrderId() == "" || m.GetVersion() <= 0 {
		return permanent("UndoMoneyChanged without undo_id, order_id or version")
	}
	switch m.GetBookingState() {
	case paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED:
	case paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED:
		if _, known := paymentv1.UndoRefusal_name[int32(m.GetCode())]; !known || m.GetCode() == paymentv1.UndoRefusal_UNDO_REFUSAL_UNSPECIFIED {
			return permanent("refused undo %q without a known code", m.GetUndoId())
		}
	default:
		return permanent("undo %q with booking state %d", m.GetUndoId(), int32(m.GetBookingState()))
	}
	_, err := h.orders.ApplyUndoAnswer(ctx, store.UndoAnswer{
		UndoID: m.GetUndoId(), OrderID: m.GetOrderId(), Version: m.GetVersion(),
		Booking: m.GetBookingState(), Code: m.GetCode(), Transfer: m.GetTransferState(),
		CommissionBack: m.GetCommissionBack(), SellerNet: m.GetSellerNet(), LateMoney: m.GetLateMoney(), CashDone: m.GetCashDone(),
	}, time.Now())
	if errors.Is(err, store.ErrUndoNotFound) {
		return permanent("undo %q not found", m.GetUndoId())
	}
	return err
}

func (h *PaymentHandler) applySettled(ctx context.Context, payload []byte) error {
	var settled paymentv1.PaymentSettled
	if err := proto.Unmarshal(payload, &settled); err != nil {
		return permanent("unmarshal PaymentSettled: %v", err)
	}
	if settled.GetOrderId() == "" {
		return permanent("PaymentSettled missing order_id")
	}
	return h.settle(ctx, &settled)
}

func (h *PaymentHandler) settle(ctx context.Context, settled *paymentv1.PaymentSettled) error {
	if settled.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PAID {
		h.logger.InfoContext(ctx, "payment not settled; no PAID transition",
			"order_id", settled.GetOrderId(), "status", int(settled.GetStatus()))
		return nil
	}

	if _, err := h.orders.GetOrder(ctx, settled.GetOrderId()); err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return permanent("order %q not found for settled payment", settled.GetOrderId())
		}
		return fmt.Errorf("get order %q: %w", settled.GetOrderId(), err)
	}

	paid, err := h.orders.UpdateOrderStatusFrom(ctx, settled.GetOrderId(), store.OrderStatusPaid,
		order.AllowedFrom(store.OrderStatusPaid, order.ActorSystem), "")
	switch {
	case err == nil:
		h.logger.InfoContext(ctx, "order transitioned to PAID from PaymentSettled",
			"order_id", paid.ID, "payment_id", settled.GetPaymentId())
	case errors.Is(err, store.ErrOrderNotFound):
		return permanent("order %q not found for settled payment", settled.GetOrderId())
	case errors.Is(err, store.ErrStatusConflict):
		current, gerr := h.orders.GetOrder(ctx, settled.GetOrderId())
		if gerr != nil {
			return fmt.Errorf("get order %q: %w", settled.GetOrderId(), gerr)
		}
		paid = current
		h.logger.WarnContext(ctx, "settled payment for an order that is no longer pending; acknowledged without change",
			"order_id", paid.ID, "status", int(paid.Status), "payment_id", settled.GetPaymentId())
	default:
		return fmt.Errorf("transition order %q to PAID: %w", settled.GetOrderId(), err)
	}

	if h.promo != nil && paid.VoucherCode != "" && paid.PaidAt != nil {
		if _, err := h.promo.CommitReservation(ctx, &promotionv1.CommitReservationRequest{ReservationId: paid.ID}); err != nil {
			return fmt.Errorf("commit voucher for order %q: %w", paid.ID, err)
		}
		h.logger.InfoContext(ctx, "committed voucher reservation on settle",
			"order_id", paid.ID, "voucher_code", paid.VoucherCode)
	}
	if h.promo != nil && paid.PlatformVoucherCode != "" && paid.CheckoutID != "" && paid.PaidAt != nil {
		if _, err := h.promo.CommitReservation(ctx, &promotionv1.CommitReservationRequest{ReservationId: "platform:" + paid.CheckoutID}); err != nil {
			return fmt.Errorf("commit platform voucher for checkout %q: %w", paid.CheckoutID, err)
		}
		h.logger.InfoContext(ctx, "committed platform voucher reservation on settle",
			"order_id", paid.ID, "checkout_id", paid.CheckoutID)
	}
	h.clearSettled(ctx, paid)
	return nil
}

func (h *PaymentHandler) clearSettled(ctx context.Context, paid store.Order) {
	if h.promo == nil || paid.PaidAt == nil || paid.VoucherSettleState != store.VoucherSettleCommit {
		return
	}
	if _, err := h.orders.ClearVoucherSettleState(ctx, paid.ID, paid.VoucherSettleState); err != nil {
		h.logger.WarnContext(ctx, "failed to clear the voucher settle state",
			"order_id", paid.ID, "err", err)
	}
}
