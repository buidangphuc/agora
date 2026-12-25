package orderv1_test

import (
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheOrderContractNamesXu(t *testing.T) {
	messages := orderv1.File_platform_order_v1_order_proto.Messages()
	for name, number := range map[string]int32{
		"Order": 28, "OrderPlaced": 10, "OrderPaidEvent": 13, "CheckoutGroupQuote": 11, "CreateOrderRequest": 8, "PreviewCheckoutRequest": 5, "PreviewCheckoutResponse": 12,
	} {
		found := messages.ByName(protoreflect.Name(name)).Fields().ByName("xu_amount")
		if found == nil || int32(found.Number()) != number {
			t.Errorf("%s has no xu_amount = %d", name, number)
		}
	}
	if f := messages.ByName("CreateOrderRequest").Fields().ByName("expected_total_amount"); f == nil || !f.HasOptionalKeyword() {
		t.Error("expected_total_amount is not optional: 0 dong could not be told from no value")
	}
	raw, err := os.ReadFile("order.proto")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(strings.ReplaceAll(string(raw), "//", " ")), " ")
	for _, rule := range []string{
		"The value of the order is total_amount + xu_amount.",
		"total_amount = items_subtotal + shipping_fee - discount_amount - xu_amount.",
		"its value is total_amount + xu_amount.",
	} {
		if !strings.Contains(text, rule) {
			t.Errorf("order.proto does not say %q", rule)
		}
	}
}
