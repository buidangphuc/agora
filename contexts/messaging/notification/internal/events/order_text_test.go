package events_test

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func at(t *testing.T, instant string) *timestamppb.Timestamp {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, instant)
	if err != nil {
		t.Fatalf("parse %q: %v", instant, err)
	}
	return timestamppb.New(ts)
}

func requireOrderText(t *testing.T, n *notificationv1.Notification, user, link string, inBody ...string) {
	t.Helper()
	if n.GetUserId() != user || n.GetLinkUrl() != link || n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
		t.Errorf("notification = %v, want an ORDER one for %s that links %s", n, user, link)
	}
	for _, part := range inBody {
		if !strings.Contains(n.GetBody(), part) {
			t.Errorf("body %q does not contain %q", n.GetBody(), part)
		}
	}
}

func TestAShippedOrderNamesItsCarrierOrTheGenericOne(t *testing.T) {
	for carrier, named := range map[string]string{
		"":      "đơn vị vận chuyển",
		"   ":   "đơn vị vận chuyển",
		" GHN ": "GHN",
	} {
		t.Run(carrier, func(t *testing.T) {
			event := shipped()
			event.Carrier = carrier
			n := buildOrder(t, event)
			if want := "Đơn hàng đã được giao cho " + named; n.GetTitle() != want {
				t.Errorf("title = %q, want %q", n.GetTitle(), want)
			}
			requireOrderText(t, n, "buyer-1", "/account/orders/ord-1", "GHN-VN-123")
		})
	}
}

func TestANewOrderNamesItsIdAndAmountWithCurrency(t *testing.T) {
	for name, event := range map[string]proto.Message{
		"cash on delivery": placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD),
		"paid online":      paid(),
	} {
		t.Run(name, func(t *testing.T) {
			requireOrderText(t, buildOrder(t, event), "S1", "/seller/orders/O1", "O1", "250000 VND")
		})
	}
}

func TestANewOrderNamesItsValueWithXu(t *testing.T) {
	cod, online := placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD), paid()
	cod.TotalAmount, cod.XuAmount = 60000, 40000
	online.TotalAmount, online.XuAmount = 0, 100000
	for name, event := range map[string]proto.Message{"cash on delivery": cod, "paid online": online} {
		t.Run(name, func(t *testing.T) {
			requireOrderText(t, buildOrder(t, event), "S1", "/seller/orders/O1", "(100000 VND)")
		})
	}
}

func TestANewOrderNamesItsShipByDateInVietnam(t *testing.T) {
	cod, online := placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD), paid()
	cod.ShipBy, online.ShipBy = at(t, "2026-11-02T17:00:00Z"), at(t, "2026-11-02T17:00:00Z")
	for name, event := range map[string]proto.Message{"cash on delivery": cod, "paid online": online} {
		t.Run(name, func(t *testing.T) {
			requireOrderText(t, buildOrder(t, event), "S1", "/seller/orders/O1", "O1", "250000 VND", "03/11/2026")
		})
	}
}

func TestANewOrderWithoutAShipByDateShowsNoDate(t *testing.T) {
	event := paid()
	event.ShipBy = nil
	if body := buildOrder(t, event).GetBody(); strings.Contains(body, "/") {
		t.Fatalf("body %q shows a date that the event does not carry", body)
	}
}

func TestDeadlinesAreShownInVietnamTime(t *testing.T) {
	for _, tc := range []struct{ due, shown string }{
		{"2026-01-01T17:00:00Z", "00:00 02/01/2026"},
		{"2026-01-01T16:59:00Z", "23:59 01/01/2026"},
	} {
		t.Run("payment due "+tc.due, func(t *testing.T) {
			event := reminder()
			event.PaymentDueAt = at(t, tc.due)
			requireOrderText(t, buildOrder(t, event), "B1", "/checkout/pay/O1", "O1", "250000 VND", tc.shown)
		})
	}
	t.Run("return window", func(t *testing.T) {
		event := completed("O1", orderv1.CompletedBy(0))
		event.ReturnWindowEndsAt = at(t, "2026-12-31T17:00:00Z")
		requireOrderText(t, buildOrder(t, event), "B1", "/account/orders/O1", "O1", "01/01/2027")
	})
}

func TestARefundNamesTheOrderAndTheRefundedAmount(t *testing.T) {
	n := buildOrder(t, &orderv1.ReturnRefunded{OrderId: "O1", BuyerId: "B1", SellerId: "S1", RefundAmount: 120000})
	requireOrderText(t, n, "B1", "/account/orders/O1", "O1", "120000")
}

func TestOnlyACashOnDeliveryOrderIsAnnouncedAtPlacement(t *testing.T) {
	methods := []paymentv1.PaymentMethod{99}
	for v := range paymentv1.PaymentMethod_name {
		methods = append(methods, paymentv1.PaymentMethod(v))
	}
	for _, method := range methods {
		t.Run(method.String(), func(t *testing.T) {
			announced := buildOrder(t, placed(method)) != nil
			if want := method == paymentv1.PaymentMethod_PAYMENT_METHOD_COD; announced != want {
				t.Fatalf("seller told at placement: %v, want %v", announced, want)
			}
		})
	}
}

func TestAShippedOrderWithoutATrackingCodeNamesTheOrderInstead(t *testing.T) {
	for _, code := range []string{"", "  \t"} {
		event := shipped()
		event.TrackingCode = code
		n := buildOrder(t, event)
		requireOrderText(t, n, "buyer-1", "/account/orders/ord-1", "ord-1")
		if strings.Contains(n.GetBody(), "Mã vận đơn") {
			t.Errorf("tracking code %q: body %q mentions a tracking code", code, n.GetBody())
		}
	}
}

func TestAShipReminderNamesTheOrderAndItsShipByTime(t *testing.T) {
	event := shipReminder()
	event.ShipBy = at(t, "2026-11-02T17:00:00Z")
	requireOrderText(t, buildOrder(t, event), "S1", "/seller/orders/O1", "O1", "00:00 03/11/2026")

	event.ShipBy = nil
	n := buildOrder(t, event)
	requireOrderText(t, n, "S1", "/seller/orders/O1", "O1")
	if strings.Contains(n.GetBody(), "/") {
		t.Errorf("body %q shows a date that the event does not carry", n.GetBody())
	}
}
