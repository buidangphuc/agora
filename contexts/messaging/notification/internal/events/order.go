package events

import (
	"context"
	"fmt"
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
			for _, n := range notices {
				if err := notifyRespectingPrefs(ctx, tx, logger, n); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

func orderNotification(user string, audience notificationv1.NotificationAudience, title, body, link string) *notificationv1.Notification {
	return &notificationv1.Notification{
		UserId:   user,
		Audience: audience,
		Title:    title,
		Body:     body,
		Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER,
		LinkUrl:  link,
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
		Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER,
		LinkUrl:  link,
	}
}

// build maps a decoded order event to its notifications; none means nobody to notify.
func buildOrderNotification(ctx context.Context, logger *slog.Logger, msg proto.Message) ([]*notificationv1.Notification, error) {
	skip := func(what string) ([]*notificationv1.Notification, error) {
		logger.WarnContext(ctx, "order event missing recipient; skipping", "event", what)
		return nil, nil
	}
	const buyer = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
	const seller = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
	one := func(user string, audience notificationv1.NotificationAudience, title, body, link string) []*notificationv1.Notification {
		return []*notificationv1.Notification{orderNotification(user, audience, title, body, link)}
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
		return one(e.GetBuyerId(), buyer, "Đơn hàng sắp hết hạn thanh toán",
			fmt.Sprintf("Đơn %s (%d %s) cần thanh toán trước %s", e.GetOrderId(), e.GetTotalAmount(), e.GetCurrency(),
				formatVN(e.GetPaymentDueAt(), "15:04 02/01/2006")),
			"/checkout/pay/"+e.GetOrderId()), nil
	case *orderv1.OrderShipReminder:
		if e.GetSellerId() == "" {
			return skip("OrderShipReminder")
		}
		body := "Đơn " + e.GetOrderId() + " chưa được gửi"
		if e.GetShipBy() != nil {
			body += ". Hạn gửi hàng: " + formatVN(e.GetShipBy(), "15:04 02/01/2006")
		}
		return one(e.GetSellerId(), seller, "Đơn hàng đã quá hạn gửi", body, "/seller/orders/"+e.GetOrderId()), nil
	case *orderv1.OrderCompleted:
		if e.GetBuyerId() == "" {
			return skip("OrderCompleted")
		}
		return one(e.GetBuyerId(), buyer, "Đơn hàng đã hoàn tất",
			fmt.Sprintf("Đơn %s đã hoàn tất. Hãy đánh giá sản phẩm; có thể trả hàng đến hết %s", e.GetOrderId(),
				formatVN(e.GetReturnWindowEndsAt(), "02/01/2006")),
			"/account/orders/"+e.GetOrderId()), nil
	case *orderv1.ReturnChanged:
		if e.GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_PENDING {
			return nil, nil
		}
		if e.GetSellerId() == "" {
			return skip("ReturnChanged")
		}
		return one(e.GetSellerId(), seller, "Yêu cầu trả hàng mới",
			"Đơn "+e.GetOrderId()+" có yêu cầu trả hàng mới", "/seller/orders/"+e.GetOrderId()+"?tab=returns"), nil
	case *orderv1.UndoDecided:
		return undoNotices(ctx, logger, e), nil
	case *orderv1.UndoProgressed:
		if e.GetMoneyState() != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
			return nil, nil
		}
		if e.GetBuyerId() == "" {
			return skip("UndoProgressed")
		}
		return one(e.GetBuyerId(), buyer, "Người bán báo đã hoàn tiền",
			"Người bán báo đã hoàn tiền cho đơn "+e.GetOrderId()+" ngoài hệ thống. "+returnedXuText(e.GetXu())+"Nếu chưa nhận được tiền, hãy báo trong 7 ngày",
			"/account/orders/"+e.GetOrderId()+"?tab=returns"), nil
	}
	return nil, nil
}

func undoNotices(ctx context.Context, logger *slog.Logger, e *orderv1.UndoDecided) []*notificationv1.Notification {
	var notices []*notificationv1.Notification
	addNotice := func(n *notificationv1.Notification) {
		if n.GetUserId() == "" {
			logger.WarnContext(ctx, "order event missing recipient; skipping", "event", "UndoDecided")
			return
		}
		notices = append(notices, n)
	}
	add := func(user, title, body, link string) {
		audience := notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
		if strings.HasPrefix(link, "/seller/") {
			audience = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
		}
		addNotice(orderNotification(user, audience, title, body, link))
	}
	id, order := e.GetOrderId(), "/account/orders/"+e.GetOrderId()
	accepted := "Đơn " + id + " được chấp nhận hoàn " + partsText(e.GetMoney(), e.GetXu(), e.GetCurrency()) + "."
	switch {
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_CANCEL && endedByDelivery(e.GetCancelReason()):
		addNotice(codedOrderNotice(e.GetBuyerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER, returnedToBuyer(e), order))
		addNotice(codedOrderNotice(e.GetSellerId(),
			notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER,
			&notificationv1.NotificationParams{OrderId: &e.OrderId, CancelReason: &e.CancelReason}, "/seller/orders/"+id))
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_CANCEL:
		if title, body := cancelText(e); title != "" {
			add(e.GetBuyerId(), title, body, order)
		}
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_RETURN && e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		add(e.GetBuyerId(), "Yêu cầu trả hàng đã được chấp nhận hoàn", accepted, order)
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_GOODWILL && e.GetMoney() == 0 &&
		(e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH):
		add(e.GetBuyerId(), "Đơn hàng được chấp nhận hoàn xu", accepted, order)
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_GOODWILL && e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER:
		add(e.GetBuyerId(), "Đơn hàng được chấp nhận hoàn tiền", accepted, order)
	case e.GetKind() == orderv1.UndoKind_UNDO_KIND_GOODWILL && e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH:
		cash := partsText(e.GetMoney(), 0, e.GetCurrency())
		add(e.GetBuyerId(), "Người bán cần trả bạn tiền mặt",
			"Người bán cần trả bạn "+cash+" tiền mặt cho đơn "+id+". "+returnedXuText(e.GetXu())+"Nếu chưa nhận được, hãy khiếu nại sau 3 ngày.",
			order+"?tab=returns")
		if e.GetActor() == orderv1.UndoActor_UNDO_ACTOR_STAFF {
			add(e.GetSellerId(), "Bạn cần trả tiền mặt cho người mua",
				"Agora đã chấp nhận hoàn "+cash+" cho đơn "+id+`. Trả tiền mặt cho người mua, rồi bấm "Đã trả".`,
				"/seller/orders/"+id+"?tab=returns")
		}
	}
	return notices
}

func endedByDelivery(reason orderv1.CancelReason) bool {
	switch reason {
	case orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
		orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:
		return true
	}
	return false
}

func returnedToBuyer(e *orderv1.UndoDecided) *notificationv1.NotificationParams {
	params := &notificationv1.NotificationParams{OrderId: &e.OrderId, CancelReason: &e.CancelReason}
	if e.GetSalePaidAt() != nil && e.GetMoney() > 0 {
		params.Amount, params.Currency = &e.Money, &e.Currency
	}
	if e.GetXu() > 0 {
		params.Xu = &e.Xu
	}
	return params
}

func cancelText(e *orderv1.UndoDecided) (title, body string) {
	switch e.GetCancelReason() {
	case orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:
		return "Đơn hàng đã bị hủy do quá hạn thanh toán",
			"Đơn " + e.GetOrderId() + " đã bị hủy vì không được thanh toán đúng hạn"
	case orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE:
		body = "Đơn " + e.GetOrderId() + " đã bị hủy vì người bán không thể giao hàng"
		if e.GetSalePaidAt() != nil && e.GetMoney()+e.GetXu() > 0 {
			body += ". " + partsText(e.GetMoney(), e.GetXu(), e.GetCurrency()) + " sẽ được hoàn lại"
		}
		return "Đơn hàng đã bị hủy vì người bán không thể giao hàng", body
	}
	return "", ""
}

func returnedXuText(xu int64) string {
	if xu == 0 {
		return ""
	}
	return fmt.Sprintf("%d xu được trả về tài khoản xu của bạn. ", xu)
}

func partsText(money, xu int64, currency string) string {
	switch {
	case xu == 0:
		return fmt.Sprintf("%d %s", money, currency)
	case money == 0:
		return fmt.Sprintf("%d xu", xu)
	default:
		return fmt.Sprintf("%d %s và %d xu", money, currency, xu)
	}
}

func sellerNewOrder(seller, orderID string, amount int64, currency string, shipBy *timestamppb.Timestamp) *notificationv1.Notification {
	body := fmt.Sprintf("Đơn %s trị giá %d %s", orderID, amount, currency)
	if shipBy != nil {
		body += ". Hạn gửi hàng: " + formatVN(shipBy, "02/01/2006")
	}
	return orderNotification(seller, notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER, "Đơn hàng mới", body, "/seller/orders/"+orderID)
}

// Run consumes order.events until ctx is cancelled.
