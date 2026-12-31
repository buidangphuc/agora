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
	orderShippedType  = "platform.order.v1.OrderShipped"
	evOrderPlaced     = "platform.order.v1.OrderPlaced"
	evOrderPaid       = "platform.order.v1.OrderPaidEvent"
	evOrderReminder   = "platform.order.v1.OrderPaymentReminder"
	evShipReminder    = "platform.order.v1.OrderShipReminder"
	evOrderCancelled  = "platform.order.v1.OrderCancelled"
	evOrderCompleted  = "platform.order.v1.OrderCompleted"
	evReturnRequested = "platform.order.v1.ReturnRequested"
	evReturnRefunded  = "platform.order.v1.ReturnRefunded"
	evReturnSettled   = "platform.order.v1.ReturnSettledOutside"
	evDirectRefund    = "platform.order.v1.OrderRefundRecorded"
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
		case evOrderCancelled:
			msg = &orderv1.OrderCancelled{}
		case evOrderCompleted:
			msg = &orderv1.OrderCompleted{}
		case evReturnRequested:
			msg = &orderv1.ReturnRequested{}
		case evReturnRefunded:
			msg = &orderv1.ReturnRefunded{}
		case evReturnSettled:
			msg = &orderv1.ReturnSettledOutside{}
		case evDirectRefund:
			msg = &orderv1.OrderRefundRecorded{}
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

func orderNotification(user, title, body, link string) *notificationv1.Notification {
	return &notificationv1.Notification{
		UserId:  user,
		Title:   title,
		Body:    body,
		Type:    notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER,
		LinkUrl: link,
	}
}

// build maps a decoded order event to its notifications; none means nobody to notify.
func buildOrderNotification(ctx context.Context, logger *slog.Logger, msg proto.Message) ([]*notificationv1.Notification, error) {
	skip := func(what string) ([]*notificationv1.Notification, error) {
		logger.WarnContext(ctx, "order event missing recipient; skipping", "event", what)
		return nil, nil
	}
	one := func(user, title, body, link string) []*notificationv1.Notification {
		return []*notificationv1.Notification{orderNotification(user, title, body, link)}
	}
	switch e := msg.(type) {
	case *orderv1.OrderShipped:
		if e.GetOrderId() == "" || e.GetBuyerId() == "" {
			return nil, consume.Permanent(errMissing("OrderShipped order_id or buyer_id"))
		}
		carrier := strings.TrimSpace(e.GetCarrier())
		if carrier == "" {
			carrier = "đơn vị vận chuyển"
		}
		body := "Đơn " + e.GetOrderId() + " đã được người bán gửi đi"
		if code := strings.TrimSpace(e.GetTrackingCode()); code != "" {
			body = "Mã vận đơn: " + code
		}
		return one(e.GetBuyerId(), "Đơn hàng đã được giao cho "+carrier, body, "/account/orders/"+e.GetOrderId()), nil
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
		return one(e.GetBuyerId(), "Đơn hàng sắp hết hạn thanh toán",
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
		return one(e.GetSellerId(), "Đơn hàng đã quá hạn gửi", body, "/seller/orders/"+e.GetOrderId()), nil
	case *orderv1.OrderCancelled:
		title, body := cancelText(e)
		if title == "" {
			return nil, nil
		}
		if e.GetBuyerId() == "" {
			return skip("OrderCancelled")
		}
		return one(e.GetBuyerId(), title, body, "/account/orders/"+e.GetOrderId()), nil
	case *orderv1.OrderCompleted:
		if e.GetBuyerId() == "" {
			return skip("OrderCompleted")
		}
		return one(e.GetBuyerId(), "Đơn hàng đã hoàn tất",
			fmt.Sprintf("Đơn %s đã hoàn tất. Hãy đánh giá sản phẩm; có thể trả hàng đến hết %s", e.GetOrderId(),
				formatVN(e.GetReturnWindowEndsAt(), "02/01/2006")),
			"/account/orders/"+e.GetOrderId()), nil
	case *orderv1.ReturnRequested:
		if e.GetSellerId() == "" {
			return skip("ReturnRequested")
		}
		return one(e.GetSellerId(), "Yêu cầu trả hàng mới",
			"Đơn "+e.GetOrderId()+" có yêu cầu trả hàng mới", "/seller/orders/"+e.GetOrderId()+"?tab=returns"), nil
	case *orderv1.ReturnRefunded:
		if e.GetBuyerId() == "" {
			return skip("ReturnRefunded")
		}
		title, body := returnRefundText(e)
		return one(e.GetBuyerId(), title, body,
			"/account/orders/"+e.GetOrderId()), nil
	case *orderv1.ReturnSettledOutside:
		if e.GetBuyerId() == "" {
			return skip("ReturnSettledOutside")
		}
		return one(e.GetBuyerId(), "Người bán báo đã hoàn tiền",
			"Người bán báo đã hoàn tiền cho đơn "+e.GetOrderId()+" ngoài hệ thống. "+returnedXuText(e.GetXuAmount())+"Nếu chưa nhận được tiền, hãy báo trong 7 ngày",
			"/account/orders/"+e.GetOrderId()+"?tab=returns"), nil
	case *orderv1.OrderRefundRecorded:
		if e.GetBuyerId() == "" {
			return skip("OrderRefundRecorded")
		}
		return one(e.GetBuyerId(), "Đơn hàng đã được hoàn tiền",
			fmt.Sprintf("Đơn %s đã được hoàn %s", e.GetOrderId(), partsText(e.GetRefundAmount()-e.GetXuAmount(), e.GetXuAmount(), e.GetCurrency())),
			"/account/orders/"+e.GetOrderId()), nil
	}
	return nil, nil
}

func cancelText(e *orderv1.OrderCancelled) (title, body string) {
	switch e.GetReasonCode() {
	case orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:
		return "Đơn hàng đã bị hủy do quá hạn thanh toán",
			"Đơn " + e.GetOrderId() + " đã bị hủy vì không được thanh toán đúng hạn"
	case orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE:
		body = "Đơn " + e.GetOrderId() + " đã bị hủy vì người bán không thể giao hàng"
		if e.GetPreviousStatus() == orderv1.OrderStatus_ORDER_STATUS_PAID {
			body += ". " + cancelledPartsText(e.GetTotalAmount(), e.GetXuAmount())
		}
		return "Đơn hàng đã bị hủy vì người bán không thể giao hàng", body
	}
	return "", ""
}

func cancelledPartsText(money, xu int64) string {
	switch {
	case xu == 0:
		return "Số tiền đã thanh toán sẽ được hoàn lại"
	case money == 0:
		return fmt.Sprintf("%d xu đã dùng sẽ được hoàn lại", xu)
	default:
		return fmt.Sprintf("Số tiền đã thanh toán và %d xu sẽ được hoàn lại", xu)
	}
}

func returnRefundText(e *orderv1.ReturnRefunded) (title, body string) {
	title, body = "Yêu cầu trả hàng đã được hoàn tiền", fmt.Sprintf("Đơn %s đã được hoàn %d", e.GetOrderId(), e.GetRefundAmount())
	switch {
	case e.GetOrderXuAmount() == 0:
		return title, body
	case e.GetOrderTotalAmount() == 0:
		return "Yêu cầu trả hàng đã được hoàn xu", body + " xu vào tài khoản xu của bạn"
	default:
		return title, body + ": tiền về phương thức thanh toán, xu về tài khoản xu của bạn"
	}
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
	return orderNotification(seller, "Đơn hàng mới", body, "/seller/orders/"+orderID)
}

// Run consumes order.events until ctx is cancelled.
