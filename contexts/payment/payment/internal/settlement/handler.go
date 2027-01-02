package settlement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	OrderPaidEventType      = "platform.order.v1.OrderPaidEvent"
	OrderPlacedEventType    = "platform.order.v1.OrderPlaced"
	OrderCompletedEventType = "platform.order.v1.OrderCompleted"

	OrderReturnsClosedEventType = "platform.order.v1.OrderReturnsClosed"
	UndoDecidedEventType        = "platform.order.v1.UndoDecided"
	UndoMoneyRepeatedEventType  = "platform.order.v1.UndoMoneyRepeated"
	UndoProgressedEventType     = "platform.order.v1.UndoProgressed"
)

const (
	DefaultTopic    = "order.events"
	DefaultGroup    = "payment.settlement"
	DefaultDLQTopic = "order.events.payment-settlement.dlq"
)

type Applier interface {
	CreditSettlementWithBreakdown(ctx context.Context, orderID, sellerID string, eventTotal int64, b payment.Breakdown) error
	BookUndo(ctx context.Context, in store.UndoAsked) error
	MoveUndoCash(ctx context.Context, undoID string, state orderv1.UndoMoneyState) error
}

type FreeOrderSettler interface {
	SettleFreeOrder(ctx context.Context, o payment.FreeOrder) error
}

type CodShareBooker interface {
	CreditCodShare(ctx context.Context, sale store.CodSale) error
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
	if errors.Is(err, store.ErrUndoDiffers) {
		h.logger.ErrorContext(ctx, "settlement handler: booked undo differs", "err", err)
	}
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
	case OrderPaidEventType, OrderPlacedEventType, OrderCompletedEventType, OrderReturnsClosedEventType, UndoDecidedEventType,
		UndoMoneyRepeatedEventType, UndoProgressedEventType:
	default:
		return nil
	}
	if env.GetEventId() == "" {
		return permanent("envelope missing event_id")
	}
	switch env.GetType() {
	case OrderPlacedEventType:
		return h.handlePlaced(ctx, &env)
	case OrderCompletedEventType:
		return h.handleCompleted(ctx, &env)
	case OrderReturnsClosedEventType:
		return h.handleReturnsClosed(ctx, &env)
	case UndoDecidedEventType:
		return h.handleUndoDecided(ctx, &env)
	case UndoMoneyRepeatedEventType:
		return h.handleUndoRepeated(ctx, &env)
	case UndoProgressedEventType:
		return h.handleUndoProgressed(ctx, &env)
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

func (h *Handler) handleUndoDecided(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UndoDecided: %v", err)
	}
	var in store.UndoAsked
	if ev.GetStage() == orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED {
		in.CashState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	}
	return h.book(ctx, &ev, in)
}

func (h *Handler) handleUndoRepeated(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev orderv1.UndoMoneyRepeated
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UndoMoneyRepeated: %v", err)
	}
	state := ev.GetMoneyState()
	if ev.GetCashRuled() && state == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
		state = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	}
	return h.book(ctx, ev.GetUndo(), store.UndoAsked{Repeated: true, CashState: state})
}

func (h *Handler) handleUndoProgressed(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev orderv1.UndoProgressed
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UndoProgressed: %v", err)
	}
	if ev.GetUndoId() == "" {
		return permanent("UndoProgressed without an undo id")
	}
	switch ev.GetMoneyState() {
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED,
		orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED:
		return classify(h.apply.MoveUndoCash(ctx, ev.GetUndoId(), ev.GetMoneyState()), "move the cash of undo "+ev.GetUndoId())
	}
	return nil
}

func (h *Handler) book(ctx context.Context, ev *orderv1.UndoDecided, in store.UndoAsked) error {
	if ev.GetUndoId() == "" || ev.GetOrderId() == "" {
		return permanent("an undo without an undo id or an order id")
	}
	in.Invalid = invalidUndo(ev) != ""
	in.Undo = store.Undo{
		Undo: books.Undo{
			ID: ev.GetUndoId(), OrderID: ev.GetOrderId(), SellerID: ev.GetSellerId(), Kind: ev.GetKind(), Channel: ev.GetChannel(),
			BorneBy: ev.GetBorneBy(), Before: ev.GetBeforeValue(), OrderValue: ev.GetOrderValue(), Goods: ev.GetGoodsValue(),
			Shipping: ev.GetShippingValue(), Money: ev.GetMoney(), Xu: ev.GetXu(), Voucher: ev.GetPlatformVoucher(),
			VoucherGoods: ev.GetPlatformVoucherGoods(), GoodsPaid: ev.GetGoodsPaid(), GoodsUndone: ev.GetGoodsUndone(),
			AllGoodsUndone: ev.GetAllGoodsUndone(),
		},
		ReturnID: ev.GetReturnId(), Seq: ev.GetSeq(), Asked: ev.GetAskedValue(), DecidedAt: ev.GetDecidedAt().AsTime(),
	}
	return classify(h.apply.BookUndo(ctx, in), "book undo "+ev.GetUndoId())
}

func invalidUndo(ev *orderv1.UndoDecided) string {
	switch {
	case ev.GetSellerId() == "":
		return "no seller"
	case min(ev.GetValue(), ev.GetGoodsValue(), ev.GetShippingValue(), ev.GetMoney(), ev.GetXu(), ev.GetPlatformVoucher(),
		ev.GetPlatformVoucherGoods(), ev.GetBeforeValue(), ev.GetOrderValue(), ev.GetGoodsPaid(), ev.GetGoodsUndone()) < 0:
		return "a negative part"
	case ev.GetValue() != ev.GetMoney()+ev.GetXu() || ev.GetValue() != ev.GetGoodsValue()+ev.GetShippingValue():
		return "the parts do not add up to the value"
	case ev.GetPlatformVoucherGoods() > ev.GetPlatformVoucher():
		return "a goods part of the voucher above the voucher"
	case ev.GetGoodsUndone() > ev.GetGoodsPaid() || ev.GetGoodsUndone() < ev.GetGoodsValue():
		return "goods undone that do not fit"
	case ev.GetBeforeValue()+ev.GetValue() > ev.GetOrderValue():
		return "more than the value of the order"
	case ev.GetBorneBy() != orderv1.UndoBearer_UNDO_BEARER_SELLER && ev.GetBorneBy() != orderv1.UndoBearer_UNDO_BEARER_AGORA:
		return "an unknown bearer"
	}
	channel := ev.GetChannel()
	sends := channel == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
	cash := channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	if cash && ev.GetReturnId() == "" {
		return "a cash undo without a return id"
	}
	switch ev.GetKind() {
	case orderv1.UndoKind_UNDO_KIND_CANCEL:
		if ev.GetUndoId() != "cancel:"+ev.GetOrderId() {
			return "the id is not the one of a cancel"
		}
		if sends || channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
			return ""
		}
	case orderv1.UndoKind_UNDO_KIND_RETURN:
		if ev.GetReturnId() == "" || ev.GetUndoId() != "return:"+ev.GetReturnId() {
			return "the id is not the one of a return"
		}
		if sends || cash {
			return ""
		}
	case orderv1.UndoKind_UNDO_KIND_GOODWILL:
		if reason := impossibleGoodwill(ev); reason != "" {
			return reason
		}
		if sends || cash {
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
	case ev.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER && ev.GetReturnId() != "":
		return "a provider refund with a return id"
	}
	return ""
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
	if paid.ItemsSubtotal == nil || paid.ShippingFee == nil || paid.ShopDiscountAmount == nil || paid.PlatformDiscountAmount == nil {
		return permanent("order %q: no price breakdown", paid.GetOrderId())
	}
	b := payment.Breakdown{
		ItemsSubtotal: paid.GetItemsSubtotal(), ShippingFee: paid.GetShippingFee(),
		ShopDiscount: paid.GetShopDiscountAmount(), PlatformDiscount: paid.GetPlatformDiscountAmount(),
	}
	if b.ItemsSubtotal < 0 || b.ShippingFee < 0 || b.ShopDiscount < 0 || b.PlatformDiscount < 0 || b.ShopDiscount > b.ItemsSubtotal {
		return permanent("order %q: inconsistent price breakdown", paid.GetOrderId())
	}
	return classify(h.apply.CreditSettlementWithBreakdown(ctx, paid.GetOrderId(), seller, paid.GetTotalAmount(), b),
		"credit settlement for order "+paid.GetOrderId())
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
		errors.Is(err, store.ErrUndoDiffers) || errors.Is(err, books.ErrBatchConflict) {
		return permanent("%s: %v", what, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}
