package orderv1_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var olderListNames = regexp.MustCompile(`\b(RefundedReturns?|ValuedReturns?|refunded_returns|valued_returns|refundedReturns|valuedReturns|PAYMENT_REFUND_SOURCE_LEGACY|PaymentRefundSourceLegacy|RefundSourceLegacy|PaymentRefundSource\.LEGACY)\b`)

func TestTheOlderListsAreGone(t *testing.T) {
	file := orderv1.File_platform_order_v1_order_proto
	money := file.Messages().ByName("OrderMoney")
	for number, name := range map[protoreflect.FieldNumber]protoreflect.Name{10: "refunded_returns", 12: "valued_returns"} {
		if money.Fields().ByNumber(number) != nil || money.Fields().ByName(name) != nil {
			t.Errorf("OrderMoney still has %d %s", number, name)
		}
		if !money.ReservedRanges().Has(number) || !money.ReservedNames().Has(name) {
			t.Errorf("OrderMoney does not reserve %d %s", number, name)
		}
	}
	for _, message := range []protoreflect.Name{"RefundedReturn", "ValuedReturn"} {
		if file.Messages().ByName(message) != nil {
			t.Errorf("%s is still in the contract", message)
		}
	}
	if paymentv1.File_platform_payment_v1_payment_proto.Messages().ByName("WalletTransaction") != nil {
		t.Error("WalletTransaction is still in the contract")
	}
	sources := paymentv1.PaymentRefundSource(0).Descriptor()
	if sources.Values().ByNumber(4) != nil {
		t.Error("PaymentRefundSource still has the value 4")
	}
	if !sources.ReservedRanges().Has(4) || !sources.ReservedNames().Has("PAYMENT_REFUND_SOURCE_LEGACY") {
		t.Error("PaymentRefundSource does not reserve 4 PAYMENT_REFUND_SOURCE_LEGACY")
	}
	assertFields(t, "OrderMoney", map[int]string{
		6: "string seller_id", 7: "int64 items_subtotal", 8: "int64 shop_discount_amount",
		9: "int64 platform_discount_amount", 11: "bool paid_online",
	})
	if hits := namesInTheCode(t, "../../../..", []string{"apps", "contexts", "edge", "packages", "e2e"}, func(string) *regexp.Regexp { return olderListNames }); len(hits) > 0 {
		t.Errorf("code still names the older lists:\n%s", strings.Join(hits, "\n"))
	}
}

func namesInTheCode(t *testing.T, root string, tops []string, pattern func(ext string) *regexp.Regexp) []string {
	t.Helper()
	skipped := []string{"node_modules", ".next", ".venv", "gen", "dist", "migrations", "testdata", "__pycache__"}
	var hits []string
	for _, top := range tops {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if slices.Contains(skipped, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !slices.Contains([]string{".go", ".ts", ".tsx", ".py", ".feature"}, filepath.Ext(path)) || strings.Contains(path, "_pb.") {
				return nil
			}
			code, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, name := range pattern(filepath.Ext(path)).FindAllString(string(code), -1) {
				hits = append(hits, path+" "+name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return slices.Compact(hits)
}
