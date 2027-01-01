package orderv1_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var olderFeedbackWords = []string{
	"ListOrderReturns", "listOrderReturns", "CashState", "isCashState", "getCashText",
	"BUYER_CASH_TEXT", "SELLER_CASH_TEXT", "STAFF_CASH_TEXT", "RETURN_KIND_TEXT", "getReturnKindText",
	"getReturnReasonText", "refundTransferText", "MoneyNoticeCode",
}

func TestTheOlderFeedbackIsGone(t *testing.T) {
	file := orderv1.File_platform_order_v1_order_proto
	if file.Services().ByName("OrderService").Methods().ByName("ListOrderReturns") != nil {
		t.Error("OrderService still has ListOrderReturns")
	}
	for _, message := range []protoreflect.Name{"ListOrderReturnsRequest", "ListOrderReturnsResponse"} {
		if file.Messages().ByName(message) != nil {
			t.Errorf("%s is still in the contract", message)
		}
	}
	removed := map[protoreflect.Name]map[protoreflect.FieldNumber]protoreflect.Name{
		"OrderReturn": {
			11: "auto_refund_at", 12: "cash_part", 13: "xu_part", 14: "voucher_part", 15: "valued_at", 17: "money_state",
		},
		"StaffReturnRow": {1: "return_request", 2: "paid_online"},
	}
	kept := contractFieldNames(t)
	var inGo, elsewhere []string
	for message, fields := range removed {
		m := file.Messages().ByName(message)
		for number, name := range fields {
			if m.Fields().ByNumber(number) != nil || m.Fields().ByName(name) != nil {
				t.Errorf("%s still has %d %s", message, number, name)
			}
			if !m.ReservedRanges().Has(number) || !m.ReservedNames().Has(name) {
				t.Errorf("%s does not reserve %d %s", message, number, name)
			}
			if kept[string(name)] {
				continue
			}
			camel := camelCase(string(name))
			inGo = append(inGo, "Get"+strings.ToUpper(camel[:1])+camel[1:])
			elsewhere = append(elsewhere, camel)
		}
	}
	goPattern := regexp.MustCompile(`\b(` + strings.Join(append(inGo, "ListOrderReturns"), "|") + `)\b`)
	otherPattern := regexp.MustCompile(`\b(` + strings.Join(append(elsewhere, olderFeedbackWords...), "|") + `)\b`)
	hits := namesInTheCode(t, "../../../..", []string{"apps", "contexts", "edge", "packages", "e2e", "tools/seed"},
		func(ext string) *regexp.Regexp {
			if ext == ".go" {
				return goPattern
			}
			return otherPattern
		})
	if len(hits) > 0 {
		t.Errorf("code still names the older feedback:\n%s", strings.Join(hits, "\n"))
	}
}

func camelCase(name string) string {
	parts := strings.Split(name, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

func contractFieldNames(t *testing.T) map[string]bool {
	t.Helper()
	field := regexp.MustCompile(`(?m)^\s*(?:(?:repeated|optional)\s+)?(?:map<[^>]+>|[\w.]+)\s+(\w+)\s*=\s*\d+`)
	names := map[string]bool{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".proto" {
			return err
		}
		raw, err := os.ReadFile(path)
		for _, m := range field.FindAllStringSubmatch(string(raw), -1) {
			names[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}
