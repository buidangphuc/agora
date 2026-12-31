package settlement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	OrderPaidEventType      = "platform.order.v1.OrderPaidEvent"
	OrderPlacedEventType    = "platform.order.v1.OrderPlaced"
	OrderCancelledEventType = "platform.order.v1.OrderCancelled"
	ReturnRefundedEventType = "platform.order.v1.ReturnRefunded"
	OrderCompletedEventType = "platform.order.v1.OrderCompleted"

	CodPlatformShareReversedEventType = "platform.order.v1.CodPlatformShareReversed"
	OrderReturnsClosedEventType       = "platform.order.v1.OrderReturnsClosed"
	UndoDecidedEventType              = "platform.order.v1.UndoDecided"
)

var skippedNoBreakdown, _ = otel.Meter("payment/settlement").Int64Counter("payment_commission_skipped")

const (
	DefaultTopic    = "order.events"
	DefaultGroup    = "payment.settlement"
	DefaultDLQTopic = "order.events.payment-settlement.dlq"
)

type Applier interface {
	CreditSettlement(ctx context.Context, orderID, sellerID string, eventTotal int64) error
	RefundCancelledOrder(ctx context.Context, orderID string) error
	RefundReturn(ctx context.Context, orderID, returnID string, amount int64) error
	BookUndo(ctx context.Context, u payment.Undo) error
}

type BreakdownApplier interface {
	CreditSettlementWithBreakdown(ctx context.Context, orderID, sellerID string, eventTotal int64, b payment.Breakdown) error
}

type Voider interface {
	VoidCancelledOrder(ctx context.Context, orderID string) error
}

type FreeOrderSettler interface {
	SettleFreeOrder(ctx context.Context, o payment.FreeOrder) error
}

type CodShareBooker interface {
	CreditCodShare(ctx context.Context, sale store.CodSale) error
	ReverseCodShare(ctx context.Context, reversal store.CodShareReversal) error
}

type OrderReleaser interface {
	ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error
}

type Handler struct {
	apply  Applier
	logger *slog.Logger
}

func NewHandler(apply Applier, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{apply: apply, logger: logger}
}

func (h *Handler) Handle(ctx context.Context, r consume.Record) error {
	err := h.handle(ctx, r.Value)
	if errors.Is(err, errPermanent) {
		h.logger.WarnContext(ctx, "settlement handler: permanent failure", "err", err)
	}
	return err
}

var errPermanent = errors.New("permanent")

func permanent(format string, args ...any) error {
	return consume.Permanent(fmt.Errorf("%w: %s", errPermanent, fmt.Sprintf(format, args...)))
}

func (h *Handler) handle(ctx context.Context, value []byte) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	switch env.GetType() {
	case OrderPaidEventType, OrderPlacedEventType, OrderCancelledEventType, ReturnRefundedEventType, OrderCompletedEventType, CodPlatformShareReversedEventType, OrderReturnsClosedEventType, UndoDecidedEventType:
	default:
		return nil
	}
	if env.GetEventId() == "" {
		return permanent("envelope missing event_id")
	}
	switch env.GetType() {
	case OrderPlacedEventType:
		return h.handlePlaced(ctx, &env)
	case OrderCancelledEventType:
		return h.handleCancelled(ctx, &env)
	case ReturnRefundedEventType:
		return h.handleReturnRefunded(ctx, &env)
	case OrderCompletedEventType:
		return h.handleCompleted(ctx, &env)
	case CodPlatformShareReversedEventType:
		return h.handleShareReversed(ctx, &env)
	case OrderReturnsClosedEventType:
		return h.handleReturnsClosed(ctx, &env)
	case UndoDecidedEventType:
		return h.handleUndoDecided(ctx, &env)
	}
	return h.handlePaid(ctx, &env)
}

func (h *Handler) handlePlaced(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var placed orderv1.OrderPlaced
	if err := proto.Unmarshal(env.GetPayload(), &placed); err != nil {
		return permanent("unmarshal OrderPlaced: %v", err)
	}
	settler, ok := h.apply.(FreeOrderSettler)
	if !ok || placed.GetPaymentMethod() != paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED {
		return nil
	}
	switch {
	case placed.GetOrderId() == "":
		return permanent("OrderPlaced missing order_id")
	case placed.GetTotalAmount() != 0:
		return permanent("OrderPlaced %s needs no payment but has a total of %d", placed.GetOrderId(), placed.GetTotalAmount())
	}
	err := settler.SettleFreeOrder(ctx, payment.FreeOrder{
		OrderID: placed.GetOrderId(), BuyerID: placed.GetBuyerId(), Currency: placed.GetCurrency(), XuAmount: placed.GetXuAmount(),
	})
	return classify(err, "settle free order "+placed.GetOrderId())
}

func (h *Handler) handleCompleted(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var done orderv1.OrderCompleted
	if err := proto.Unmarshal(env.GetPayload(), &done); err != nil {
		return permanent("unmarshal OrderCompleted: %v", err)
	}
	booker, ok := h.apply.(CodShareBooker)
	cash, xu, voucher := done.GetTotalAmount(), done.GetXuAmount(), done.GetPlatformDiscountAmount()
	if !ok || done.GetPaidOnline() || (cash == 0 && xu == 0 && voucher == 0) {
		return nil
	}
	if done.GetOrderId() == "" || done.GetSellerId() == "" || cash < 0 || xu < 0 || voucher < 0 {
		return permanent("OrderCompleted %q without an order, a seller or valid amounts", done.GetOrderId())
	}
	return classify(booker.CreditCodShare(ctx, store.CodSale{OrderID: done.GetOrderId(), SellerID: done.GetSellerId(), Cash: cash, Xu: xu, Voucher: voucher}),
		"credit the platform share of order "+done.GetOrderId())
}

func (h *Handler) handleReturnsClosed(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var closed orderv1.OrderReturnsClosed
	if err := proto.Unmarshal(env.GetPayload(), &closed); err != nil {
		return permanent("unmarshal OrderReturnsClosed: %v", err)
	}
	releaser, ok := h.apply.(OrderReleaser)
	if !ok {
		return nil
	}
	if closed.GetOrderId() == "" || closed.GetSellerId() == "" || closed.GetClosedAt() == nil {
		return permanent("OrderReturnsClosed %q without an order, a seller or a time", closed.GetOrderId())
	}
	return classify(releaser.ReleaseOrder(ctx, closed.GetOrderId(), closed.GetSellerId(), closed.GetClosedAt().AsTime()),
		"release order "+closed.GetOrderId())
}

func (h *Handler) handleShareReversed(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev orderv1.CodPlatformShareReversed
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal CodPlatformShareReversed: %v", err)
	}
	booker, ok := h.apply.(CodShareBooker)
	if !ok {
		return nil
	}
	xu, voucher := ev.GetXuAmount(), ev.GetPlatformDiscountAmount()
	if ev.GetReturnId() == "" || ev.GetOrderId() == "" || ev.GetSellerId() == "" || xu < 0 || voucher < 0 || xu+voucher == 0 {
		return permanent("CodPlatformShareReversed %q without a return, an order, a seller or a valid amount", ev.GetReturnId())
	}
	return classify(booker.ReverseCodShare(ctx, store.CodShareReversal{
		ReturnID: ev.GetReturnId(), OrderID: ev.GetOrderId(), SellerID: ev.GetSellerId(), Xu: xu, Voucher: voucher,
	}), "reverse the platform share of return "+ev.GetReturnId())
}

func (h *Handler) handleUndoDecided(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UndoDecided: %v", err)
	}
	if reason := impossibleUndo(&ev); reason != "" {
		return permanent("UndoDecided %q: %s", ev.GetUndoId(), reason)
	}
	return classify(h.apply.BookUndo(ctx, payment.Undo{
		ID: ev.GetUndoId(), OrderID: ev.GetOrderId(), SellerID: ev.GetSellerId(), ReturnID: ev.GetReturnId(),
		Kind: ev.GetKind(), Channel: ev.GetChannel(), Value: ev.GetValue(), Money: ev.GetMoney(), Xu: ev.GetXu(),
		Voucher: ev.GetPlatformVoucher(), AskedValue: ev.GetAskedValue(),
		Sums: store.UndoSums{
			GoodsPaid: ev.GetGoodsPaid(), GoodsUndone: ev.GetGoodsUndone(),
			VoucherUndone: ev.GetPlatformVoucherUndone(), AllGoods: ev.GetAllGoodsUndone(),
			ValueUndone: ev.GetBeforeValue() + ev.GetValue(),
		},
	}), "book undo "+ev.GetUndoId())
}

func impossibleUndo(ev *orderv1.UndoDecided) string {
	switch {
	case ev.GetUndoId() == "" || ev.GetOrderId() == "" || ev.GetSellerId() == "":
		return "no undo, order or seller id"
	case min(ev.GetValue(), ev.GetGoodsValue(), ev.GetShippingValue(), ev.GetMoney(), ev.GetXu(), ev.GetPlatformVoucher(),
		ev.GetBeforeValue(), ev.GetOrderValue(), ev.GetGoodsPaid(), ev.GetGoodsUndone(), ev.GetShippingUndone(),
		ev.GetPlatformVoucherUndone(), ev.GetAskedValue()) < 0:
		return "a negative part"
	case ev.GetValue() != ev.GetMoney()+ev.GetXu() || ev.GetValue() != ev.GetGoodsValue()+ev.GetShippingValue():
		return "the parts do not add up to the value"
	case ev.GetGoodsUndone() > ev.GetGoodsPaid():
		return "more goods undone than paid"
	case ev.GetKind() == orderv1.UndoKind_UNDO_KIND_RETURN && ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER &&
		ev.GetValue() > ev.GetAskedValue():
		return "a value above the asked amount"
	}
	channel := ev.GetChannel()
	switch ev.GetKind() {
	case orderv1.UndoKind_UNDO_KIND_CANCEL:
		if ev.GetUndoId() != "cancel:"+ev.GetOrderId() {
			return "the id is not the one of a cancel"
		}
		if channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
			return ""
		}
	case orderv1.UndoKind_UNDO_KIND_RETURN:
		if ev.GetReturnId() == "" || ev.GetUndoId() != "return:"+ev.GetReturnId() {
			return "the id is not the one of a return"
		}
		if channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
			return ""
		}
	case orderv1.UndoKind_UNDO_KIND_GOODWILL:
		if reason := impossibleGoodwill(ev); reason != "" {
			return reason
		}
		if channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
			return ""
		}
	}
	return "a kind and channel that do not fit"
}

func impossibleGoodwill(ev *orderv1.UndoDecided) string {
	refundID, prefixed := strings.CutPrefix(ev.GetUndoId(), "rpc:")
	switch {
	case !prefixed || !payment.ValidRefundID(refundID):
		return "the id is not the one of a goodwill refund"
	case ev.GetValue() == 0:
		return "a goodwill refund of nothing"
	case ev.GetValue() > ev.GetAskedValue():
		return "a value above the asked amount"
	case ev.GetBorneBy() == orderv1.UndoBearer_UNDO_BEARER_AGORA:
		return "Agora can not pay a goodwill refund yet"
	case ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && ev.GetReturnId() == "":
		return "a cash refund without a return id"
	case ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER && ev.GetReturnId() != "":
		return "a provider refund with a return id"
	}
	return ""
}

func (h *Handler) handleReturnRefunded(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var rr orderv1.ReturnRefunded
	if err := proto.Unmarshal(env.GetPayload(), &rr); err != nil {
		return permanent("unmarshal ReturnRefunded: %v", err)
	}
	switch {
	case rr.GetReturnId() == "":
		return permanent("ReturnRefunded missing return_id")
	case rr.GetOrderId() == "":
		return permanent("ReturnRefunded missing order_id")
	case rr.GetRefundAmount() <= 0:
		return permanent("ReturnRefunded %s has non-positive refund_amount %d", rr.GetReturnId(), rr.GetRefundAmount())
	}
	if err := h.apply.RefundReturn(ctx, rr.GetOrderId(), rr.GetReturnId(), rr.GetRefundAmount()); err != nil {
		return classify(err, "refund return "+rr.GetReturnId()+" of order "+rr.GetOrderId())
	}
	return nil
}

func (h *Handler) handleCancelled(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var cancelled orderv1.OrderCancelled
	if err := proto.Unmarshal(env.GetPayload(), &cancelled); err != nil {
		return permanent("unmarshal OrderCancelled: %v", err)
	}
	if cancelled.GetOrderId() == "" {
		return permanent("OrderCancelled missing order_id")
	}
	switch cancelled.GetPreviousStatus() {
	case orderv1.OrderStatus_ORDER_STATUS_PAID:
		if err := h.apply.RefundCancelledOrder(ctx, cancelled.GetOrderId()); err != nil {
			return classify(err, "refund cancelled order "+cancelled.GetOrderId())
		}
	case orderv1.OrderStatus_ORDER_STATUS_PENDING:
		v, ok := h.apply.(Voider)
		if !ok {
			return nil
		}
		if err := v.VoidCancelledOrder(ctx, cancelled.GetOrderId()); err != nil {
			return classify(err, "void cancelled order "+cancelled.GetOrderId())
		}
	}
	return nil
}

func (h *Handler) handlePaid(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var paid orderv1.OrderPaidEvent
	if err := proto.Unmarshal(env.GetPayload(), &paid); err != nil {
		return permanent("unmarshal OrderPaidEvent: %v", err)
	}
	if paid.GetOrderId() == "" {
		return permanent("OrderPaidEvent missing order_id")
	}
	seller, err := sellerOf(&paid)
	if err != nil {
		return permanent("order %q: %v", paid.GetOrderId(), err)
	}
	what := "credit settlement for order " + paid.GetOrderId()
	ba, ok := h.apply.(BreakdownApplier)
	if !ok {
		return classify(h.apply.CreditSettlement(ctx, paid.GetOrderId(), seller, paid.GetTotalAmount()), what)
	}
	if paid.ItemsSubtotal == nil || paid.ShippingFee == nil || paid.ShopDiscountAmount == nil || paid.PlatformDiscountAmount == nil {
		skippedNoBreakdown.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", "no_breakdown")))
		return classify(h.apply.CreditSettlement(ctx, paid.GetOrderId(), seller, paid.GetTotalAmount()), what)
	}
	b := payment.Breakdown{
		ItemsSubtotal: paid.GetItemsSubtotal(), ShippingFee: paid.GetShippingFee(),
		ShopDiscount: paid.GetShopDiscountAmount(), PlatformDiscount: paid.GetPlatformDiscountAmount(),
	}
	if b.ItemsSubtotal < 0 || b.ShippingFee < 0 || b.ShopDiscount < 0 || b.PlatformDiscount < 0 || b.ShopDiscount > b.ItemsSubtotal {
		return permanent("order %q: inconsistent price breakdown", paid.GetOrderId())
	}
	return classify(ba.CreditSettlementWithBreakdown(ctx, paid.GetOrderId(), seller, paid.GetTotalAmount(), b), what)
}

func sellerOf(paid *orderv1.OrderPaidEvent) (string, error) {
	var seller string
	for _, it := range paid.GetItems() {
		switch s := it.GetSellerId(); {
		case s == "":
			return "", errors.New("line item without seller_id")
		case seller == "":
			seller = s
		case s != seller:
			return "", errors.New("line items of more than one seller")
		}
	}
	if seller == "" {
		return "", errors.New("no line items")
	}
	return seller, nil
}

func classify(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, payment.ErrNotSettled) || errors.Is(err, payment.ErrInvalidAmount) ||
		errors.Is(err, payment.ErrInvalidRefund) || errors.Is(err, store.ErrRefundIDConflict) {
		return permanent("%s: %v", what, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}
