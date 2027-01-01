package notificationv1_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

var disputeCodes = []string{
	"DISPUTE_OPENED_SELLER", "RULED_REFUND_BUYER", "RULED_REFUND_SELLER", "SELLER_OWES_RULED_BUYER",
	"SELLER_OWES_RULED_SELLER", "DISPUTE_NOT_UPHELD_BUYER", "DISPUTE_NOT_UPHELD_SELLER",
	"DISPUTE_ENDED_BY_BUYER_SELLER",
}

func TestTheDisputeNoticesHaveFixedNamesAndNumbers(t *testing.T) {
	codes := enum(t, "NotificationCode")
	comments := codeComments(t)
	for number := 130; number < 150; number++ {
		v := codes.ByNumber(protoreflect.EnumNumber(number))
		i := number - 130
		if i >= len(disputeCodes) {
			if v != nil {
				t.Errorf("NotificationCode %d is taken by %s", number, v.Name())
			}
			continue
		}
		name := disputeCodes[i]
		if v == nil || string(v.Name()) != "NOTIFICATION_CODE_"+name {
			t.Errorf("NotificationCode %d is not %s", number, name)
			continue
		}
		if !strings.HasSuffix(name, "_BUYER") && !strings.HasSuffix(name, "_SELLER") {
			t.Errorf("%s does not end with its reader", name)
		}
		if !strings.Contains(comments[name], "order_id") {
			t.Errorf("the comment of %s does not name its parameters: %q", name, comments[name])
		}
	}
	for _, name := range []string{"RULED_REFUND_SELLER", "SELLER_OWES_RULED_SELLER"} {
		if !strings.Contains(comments[name], "units?") {
			t.Errorf("the comment of %s does not name units: %q", name, comments[name])
		}
	}
	for number, want := range map[int]string{
		25: "optional bool order_money_held",
		26: "optional platform.order.v1.UndoMoneyState cash_state",
		27: "", 28: "", 29: "",
	} {
		if got := fieldAt(t, "NotificationParams", number); got != want {
			t.Errorf("NotificationParams %d is %q, want %q", number, got, want)
		}
	}
}
