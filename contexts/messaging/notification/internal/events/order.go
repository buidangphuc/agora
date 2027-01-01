package events

import (
	"context"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	orderShippedType = "platform.order.v1.OrderShipped"
	evOrderPlaced    = "platform.order.v1.OrderPlaced"
	evOrderPaid      = "platform.order.v1.OrderPaidEvent"
	evOrderReminder  = "platform.order.v1.OrderPaymentReminder"
	evShipReminder   = "platform.order.v1.OrderShipReminder"
	evOrderCompleted = "platform.order.v1.OrderCompleted"
	evUndoDecided    = "platform.order.v1.UndoDecided"
	evReturnChanged  = "platform.order.v1.ReturnChanged"
	evUndoProgressed = "platform.order.v1.UndoProgressed"
)

func NewOrderHandler(pool TxBeginner, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		var msg proto.Message
		switch env.GetType() {
		case orderShippedType:
			msg = &orderv1.OrderShipped{}
		case evOrderPlaced:
			msg = &orderv1.OrderPlaced{}
		case evOrderPaid:
			msg = &orderv1.OrderPaidEvent{}
		case evOrderReminder:
			msg = &orderv1.OrderPaymentReminder{}
		case evShipReminder:
			msg = &orderv1.OrderShipReminder{}
		case evOrderCompleted:
			msg = &orderv1.OrderCompleted{}
		case evUndoDecided:
			msg = &orderv1.UndoDecided{}
		case evReturnChanged:
			msg = &orderv1.ReturnChanged{}
		case evUndoProgressed:
			msg = &orderv1.UndoProgressed{}
		default:
			return nil
		}
		return apply(ctx, pool, orderConsumerName, env.GetEventId(), func(tx pgx.Tx) error {
			if err := unmarshal(env.GetPayload(), msg); err != nil {
				return err
			}
			notices, err := buildOrderNotification(ctx, logger, msg)
			if err != nil {
				return err
			}
			notices, err = forPeopleNotErased(ctx, tx, logger, env.GetType(), notices)
			if err != nil {
				return err
			}
			return storeOnce(ctx, tx, logger, msg, notices)
		})
	}
}

func audienceOf(code notificationv1.NotificationCode) notificationv1.NotificationAudience {
	name := notificationv1.NotificationCode_name[int32(code)]
	switch {
	case strings.HasSuffix(name, "_BUYER"):
		return notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
	case strings.HasSuffix(name, "_SELLER"):
		return notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
	}
	return notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_UNSPECIFIED
}

func codedOrderNotice(user string, code notificationv1.NotificationCode, params *notificationv1.NotificationParams, link string) *notificationv1.Notification {
	return &notificationv1.Notification{
		UserId:   user,
		Audience: audienceOf(code),
		Code:     code,
		Params:   params,
		Type:     kindOf(code),
		LinkUrl:  link,
	}
}

func storeOnce(ctx context.Context, tx pgx.Tx, logger *slog.Logger, msg proto.Message, notices []*notificationv1.Notification) error {
	for _, n := range notices {
		mark := onceOf(n.GetCode())
		if mark != "" {
			undo, _ := msg.(interface{ GetUndoId() string })
			seen, err := dedupe.Seen(ctx, tx, mark, undo.GetUndoId())
			if err != nil {
				return err
			}
			if seen {
				continue
			}
		}
		if err := notifyRespectingPrefs(ctx, tx, logger, n); err != nil {
			return err
		}
		if mark != "" {
			return nil
		}
	}
	return nil
}

// build maps a decoded order event to its notifications; none means nobody to notify.
func buildOrderNotification(ctx context.Context, logger *slog.Logger, msg proto.Message) ([]*notificationv1.Notification, error) {
	skip := func(what string) ([]*notificationv1.Notification, error) {
		logger.WarnContext(ctx, "order event missing recipient; skipping", "event", what)
		return nil, nil
	}
	unstaged := func(what string) ([]*notificationv1.Notification, error) {
		logger.InfoContext(ctx, "order event without a known stage; nobody told", "event", what)
		return nil, nil
	}
	switch e := msg.(type) {
	case *orderv1.OrderShipped:
		if e.GetOrderId() == "" || e.GetBuyerId() == "" {
			return nil, consume.Permanent(errMissing("OrderShipped order_id or buyer_id"))
		}
		params := &notificationv1.NotificationParams{OrderId: &e.OrderId}
		if code := strings.TrimSpace(e.GetTrackingCode()); code != "" {
			params.TrackingCode = &code
		}
		return []*notificationv1.Notification{codedOrderNotice(e.GetBuyerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIPPED_BUYER, params, "/account/orders/"+e.GetOrderId())}, nil
	case *orderv1.OrderPlaced:
		if e.GetPaymentMethod() != paymentv1.PaymentMethod_PAYMENT_METHOD_COD {
			return nil, nil
		}
		if e.GetSellerId() == "" {
			return skip("OrderPlaced")
		}
		return []*notificationv1.Notification{sellerNewOrder(e.GetSellerId(), e.GetOrderId(), e.GetTotalAmount()+e.GetXuAmount(), e.GetCurrency(), e.GetShipBy())}, nil
	case *orderv1.OrderPaidEvent:
		if e.GetSellerId() == "" {
			return skip("OrderPaidEvent")
		}
		return []*notificationv1.Notification{sellerNewOrder(e.GetSellerId(), e.GetOrderId(), e.GetTotalAmount()+e.GetXuAmount(), e.GetCurrency(), e.GetShipBy())}, nil
	case *orderv1.OrderPaymentReminder:
		if e.GetBuyerId() == "" {
			return skip("OrderPaymentReminder")
		}
		amount, currency := e.GetTotalAmount(), e.GetCurrency()
		return []*notificationv1.Notification{codedOrderNotice(e.GetBuyerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_PAYMENT_DUE_BUYER,
			&notificationv1.NotificationParams{OrderId: &e.OrderId, Amount: &amount, Currency: &currency, Deadline: e.GetPaymentDueAt()},
			"/checkout/pay/"+e.GetOrderId())}, nil
	case *orderv1.OrderShipReminder:
		if e.GetSellerId() == "" {
			return skip("OrderShipReminder")
		}
		return []*notificationv1.Notification{codedOrderNotice(e.GetSellerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIP_OVERDUE_SELLER,
			&notificationv1.NotificationParams{OrderId: &e.OrderId, Deadline: e.GetShipBy()},
			"/seller/orders/"+e.GetOrderId())}, nil
	case *orderv1.OrderCompleted:
		if e.GetBuyerId() == "" {
			return skip("OrderCompleted")
		}
		return []*notificationv1.Notification{codedOrderNotice(e.GetBuyerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_COMPLETED_BUYER,
			&notificationv1.NotificationParams{OrderId: &e.OrderId, Deadline: e.GetReturnWindowEndsAt()},
			"/account/orders/"+e.GetOrderId())}, nil
	case *orderv1.ReturnChanged:
		if !knownStage(e.GetStage()) {
			return unstaged("ReturnChanged")
		}
		buyer, seller := returnNotices(e)
		return tell(ctx, logger, "ReturnChanged", e, only(buyer), seller), nil
	case *orderv1.UndoDecided:
		if !knownStage(e.GetStage()) {
			return unstaged("UndoDecided")
		}
		buyer, seller := undoNotices(e)
		return tell(ctx, logger, "UndoDecided", e, only(buyer), seller), nil
	case *orderv1.UndoProgressed:
		if !knownStage(e.GetStage()) {
			return unstaged("UndoProgressed")
		}
		buyer, seller := progressNotices(e)
		return tell(ctx, logger, "UndoProgressed", e, buyer, seller), nil
	}
	return nil, nil
}

func sellerNewOrder(seller, orderID string, amount int64, currency string, shipBy *timestamppb.Timestamp) *notificationv1.Notification {
	return codedOrderNotice(seller, notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_PLACED_SELLER,
		&notificationv1.NotificationParams{OrderId: &orderID, Amount: &amount, Currency: &currency, Deadline: shipBy},
		"/seller/orders/"+orderID)
}

// Run consumes order.events until ctx is cancelled.
