package notificationv1_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

var codeBlocks = [][2]int{
	{1, 28},
	{100, 118},
	{130, 137},
	{150, 163},
}

var moneyCodes = []string{
	"ORDER_CANCELLED_UNPAID_BUYER", "ORDER_CANCELLED_REFUND_BUYER", "ORDER_CANCELLED_SELLER",
	"REFUND_SCHEDULED_BUYER", "REFUND_SCHEDULED_SELLER", "RETURN_REJECTED_BUYER", "REFUND_DECIDED_BUYER",
	"REFUND_DECIDED_SELLER", "SELLER_OWES_CASH_BUYER", "SELLER_OWES_CASH_SELLER", "SELLER_SAYS_PAID_BUYER",
	"REFUND_DELAYED_BUYER", "REFUND_ARRIVED_BUYER", "LATE_MONEY_BUYER", "CASH_CLOSED_BUYER", "CASH_CLOSED_SELLER",
	"ORDER_CANCELLED_ALREADY_REFUNDED_BUYER", "REFUND_PAID_BY_HAND_BUYER", "ORDER_CANCELLED_BEFORE_PAYMENT_BUYER",
}

var returnLineCodes = map[int]string{120: "REFUND_REQUESTED_SELLER", 121: "REFUND_NOTHING_DUE_BUYER"}

func allMoneyCodes() []string {
	return append(slices.Clone(moneyCodes), returnLineCodes[120], returnLineCodes[121])
}

func field(f protoreflect.FieldDescriptor) string {
	kind := f.Kind().String()
	switch f.Kind() {
	case protoreflect.EnumKind:
		kind = string(f.Enum().FullName())
	case protoreflect.MessageKind:
		kind = string(f.Message().FullName())
	}
	if f.HasOptionalKeyword() {
		kind = "optional " + kind
	}
	return fmt.Sprintf("%s %s", kind, f.Name())
}

func fieldAt(t *testing.T, message string, number int) string {
	t.Helper()
	m := notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName(protoreflect.Name(message))
	if m == nil {
		t.Errorf("%s is missing", message)
		return ""
	}
	f := m.Fields().ByNumber(protoreflect.FieldNumber(number))
	if f == nil {
		return ""
	}
	return field(f)
}

func enum(t *testing.T, name string) protoreflect.EnumValueDescriptors {
	t.Helper()
	e := notificationv1.File_platform_notification_v1_notification_proto.Enums().ByName(protoreflect.Name(name))
	if e == nil {
		t.Fatalf("%s is missing", name)
	}
	return e.Values()
}

func codeComments(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("notification.proto")
	if err != nil {
		t.Fatal(err)
	}
	value := regexp.MustCompile(`^NOTIFICATION_CODE_(\w+) = \d+;`)
	out := map[string]string{}
	var comment []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if text, ok := strings.CutPrefix(line, "//"); ok {
			comment = append(comment, strings.TrimSpace(text))
			continue
		}
		if m := value.FindStringSubmatch(line); m != nil {
			out[m[1]] = strings.Join(comment, " ")
		}
		comment = nil
	}
	return out
}

func TestTheMoneyNoticesHaveFixedNamesAndNumbers(t *testing.T) {
	if v := enum(t, "NotificationType").ByNumber(7); v == nil || v.Name() != "NOTIFICATION_TYPE_MONEY" {
		t.Errorf("NotificationType 7 is not NOTIFICATION_TYPE_MONEY")
	}
	audiences := enum(t, "NotificationAudience")
	for number, name := range []string{"UNSPECIFIED", "BUYER", "SELLER"} {
		v := audiences.ByNumber(protoreflect.EnumNumber(number))
		if v == nil || string(v.Name()) != "NOTIFICATION_AUDIENCE_"+name {
			t.Errorf("NotificationAudience %d is not %s", number, name)
		}
	}
	codes := enum(t, "NotificationCode")
	for i, name := range moneyCodes {
		v := codes.ByNumber(protoreflect.EnumNumber(100 + i))
		if v == nil || string(v.Name()) != "NOTIFICATION_CODE_"+name {
			t.Errorf("NotificationCode %d is not %s", 100+i, name)
		}
	}
	for i := range codes.Len() {
		number := int(codes.Get(i).Number())
		inBlock := func(block [2]int) bool { return number >= block[0] && number <= block[1] }
		if number != 0 && !slices.ContainsFunc(codeBlocks, inBlock) && returnLineCodes[number] == "" {
			t.Errorf("NotificationCode %d is taken by %s", number, codes.Get(i).Name())
		}
	}
	for number, name := range returnLineCodes {
		v := codes.ByNumber(protoreflect.EnumNumber(number))
		if v == nil || string(v.Name()) != "NOTIFICATION_CODE_"+name {
			t.Errorf("NotificationCode %d is not %s", number, name)
		}
	}
	for number, want := range map[int]string{
		22: "optional int32 units",
		18: "optional platform.order.v1.UndoKind undo_kind",
		19: "optional platform.order.v1.ReturnReason return_reason",
		20: "optional platform.order.v1.ReturnRejectReason reject_reason",
		21: "optional platform.payment.v1.PaymentMethod payment_method",
	} {
		if got := fieldAt(t, "NotificationParams", number); got != want {
			t.Errorf("NotificationParams %d is %q, want %q", number, got, want)
		}
	}
	for message, number := range map[string]int{
		"Notification": 11, "ListNotificationsRequest": 3, "MarkAsReadRequest": 2, "GetUnreadCountRequest": 1,
	} {
		want := "platform.notification.v1.NotificationAudience audience"
		if got := fieldAt(t, message, number); got != want {
			t.Errorf("%s %d is %q, want %q", message, number, got, want)
		}
	}
	comments := codeComments(t)
	for _, name := range []string{"RETURN_REQUESTED_SELLER", "REFUND_DECIDED_SELLER", "SELLER_OWES_CASH_SELLER"} {
		if !strings.Contains(comments[name], "units?") {
			t.Errorf("the comment of %s does not name units as optional: %q", name, comments[name])
		}
	}
	for _, name := range allMoneyCodes() {
		if !strings.Contains(comments[name], "order_id") {
			t.Errorf("the comment of %s does not name its parameters: %q", name, comments[name])
		}
	}
}

func TestAMoneyNoticeCarriesNoTypedText(t *testing.T) {
	params := notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName("NotificationParams").Fields()
	comments := codeComments(t)
	words := regexp.MustCompile(`\w+`)
	for _, name := range slices.Concat([]string{"RETURN_REQUESTED_SELLER"}, allMoneyCodes(), disputeCodes) {
		named := 0
		for _, word := range words.FindAllString(comments[name], -1) {
			f := params.ByName(protoreflect.Name(word))
			if f == nil {
				continue
			}
			named++
			switch {
			case f.Kind() == protoreflect.EnumKind, f.Kind() == protoreflect.Int64Kind, f.Kind() == protoreflect.Int32Kind, f.Kind() == protoreflect.BoolKind:
			case f.Kind() == protoreflect.MessageKind && f.Message().FullName() == "google.protobuf.Timestamp":
			case word == "order_id":
			default:
				t.Errorf("%s names the parameter %s, which can hold text", name, word)
			}
		}
		if named == 0 {
			t.Errorf("the comment of %s names no parameter", name)
		}
	}
}

func TestTheSentencesAndUnusedCodesAreGone(t *testing.T) {
	m := notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName("Notification")
	for number, name := range map[protoreflect.FieldNumber]protoreflect.Name{3: "title", 4: "body"} {
		if m.Fields().ByNumber(number) != nil || m.Fields().ByName(name) != nil {
			t.Errorf("Notification still has %d %s", number, name)
		}
		if !m.ReservedRanges().Has(number) || !m.ReservedNames().Has(name) {
			t.Errorf("Notification does not reserve %d %s", number, name)
		}
	}
	e := notificationv1.NotificationCode(0).Descriptor()
	for number, name := range map[protoreflect.EnumNumber]string{
		5: "ORDER_CANCELLED_PAYMENT_EXPIRED_BUYER", 6: "ORDER_CANCELLED_SELLER_UNAVAILABLE_BUYER",
		8: "ORDER_REFUNDED_BUYER", 10: "RETURN_REFUNDED_BUYER", 11: "RETURN_REFUNDED_XU_BUYER",
		12: "RETURN_REFUNDED_MONEY_AND_XU_BUYER", 13: "RETURN_SETTLED_OUTSIDE_BUYER",
	} {
		full := protoreflect.Name("NOTIFICATION_CODE_" + name)
		if e.Values().ByNumber(number) != nil || e.Values().ByName(full) != nil {
			t.Errorf("NotificationCode still has %d %s", number, name)
		}
		if !e.ReservedRanges().Has(number) || !e.ReservedNames().Has(full) {
			t.Errorf("NotificationCode does not reserve %d %s", number, name)
		}
	}
}
