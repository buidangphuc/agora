package notificationv1_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

var sellerMoneyCodes = map[int]struct {
	name   string
	params []string
}{
	150: {"PAYOUT_APPROVED_SELLER", []string{"amount"}},
	151: {"PAYOUT_PAID_SELLER", []string{"amount"}},
	152: {"PAYOUT_FAILED_SELLER", []string{"amount", "payout_failure"}},
	153: {"PAYOUT_REJECTED_SELLER", []string{"amount", "payout_reject_reason"}},
	154: {"MONEY_RELEASED_SELLER", []string{"amount", "order_id"}},
	155: {"DEBT_OPENED_SELLER", []string{"amount", "debt_cause", "order_id"}},
	156: {"DEBT_CLOSED_SELLER", []string{"adjustment_reason", "amount"}},
	157: {"WALLET_CREDITED_SELLER", []string{"adjustment_reason", "amount", "order_id"}},
	158: {"WALLET_DEBITED_SELLER", []string{"adjustment_reason", "amount", "order_id"}},
	160: {"UNMATCHED_MONEY_BUYER", []string{"amount", "order_id", "unmatched_reason"}},
	161: {"UNMATCHED_MONEY_ARRIVED_BUYER", []string{"amount", "order_id", "payment_method"}},
	162: {"UNMATCHED_MONEY_BY_HAND_BUYER", []string{"amount", "order_id"}},
	163: {"UNMATCHED_MONEY_DELAYED_BUYER", []string{"amount", "order_id"}},
}

func namedParams(comment string) []string {
	params := notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName("NotificationParams").Fields()
	var out []string
	for _, word := range regexp.MustCompile(`\w+`).FindAllString(comment, -1) {
		if params.ByName(protoreflect.Name(word)) != nil && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	slices.Sort(out)
	return out
}

func TestTheNoticesOfTheSellersMoneyHaveFixedNamesAndNumbers(t *testing.T) {
	codes := enum(t, "NotificationCode")
	comments := codeComments(t)
	for _, number := range slices.Sorted(maps.Keys(sellerMoneyCodes)) {
		want := sellerMoneyCodes[number]
		v := codes.ByNumber(protoreflect.EnumNumber(number))
		if v == nil || string(v.Name()) != "NOTIFICATION_CODE_"+want.name {
			t.Errorf("NotificationCode %d is not %s", number, want.name)
			continue
		}
		if got := namedParams(comments[want.name]); !slices.Equal(got, slices.Sorted(slices.Values(want.params))) {
			t.Errorf("the comment of %s names %v, want %v: %q", want.name, got, want.params, comments[want.name])
		}
	}
	for i := range codes.Len() {
		number := int(codes.Get(i).Number())
		if number == 159 || number >= 164 && number <= 179 {
			t.Errorf("NotificationCode %d must stay free, %s takes it", number, codes.Get(i).Name())
		}
	}
	for number, want := range map[int]string{
		30: "optional platform.payment.v1.PayoutFailure payout_failure",
		31: "optional platform.payment.v1.PayoutRejectReason payout_reject_reason",
		32: "optional platform.payment.v1.SellerDebtCause debt_cause",
		33: "optional platform.payment.v1.AdjustmentReason adjustment_reason",
		34: "optional platform.payment.v1.UnmatchedMoneyReason unmatched_reason",
		35: "", 36: "", 37: "", 38: "", 39: "",
	} {
		if got := fieldAt(t, "NotificationParams", number); got != want {
			t.Errorf("NotificationParams %d is %q, want %q", number, got, want)
		}
	}
}

func TestANoticeOfTheSellersMoneyCarriesNoTypedText(t *testing.T) {
	params := notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName("NotificationParams").Fields()
	comments := codeComments(t)
	for _, code := range sellerMoneyCodes {
		named := namedParams(comments[code.name])
		if len(named) == 0 {
			t.Errorf("the comment of %s names no parameter", code.name)
		}
		for _, name := range named {
			f := params.ByName(protoreflect.Name(name))
			switch {
			case f.Kind() == protoreflect.EnumKind, f.Kind() == protoreflect.Int64Kind, name == "order_id":
			default:
				t.Errorf("%s names the parameter %s, which can hold text", code.name, name)
			}
		}
		for _, word := range []string{"transfer code", "bank reference", "account"} {
			if strings.Contains(strings.ToLower(comments[code.name]), word) {
				t.Errorf("the comment of %s speaks of a %s", code.name, word)
			}
		}
	}
}
