package orderv1_test

import (
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestDeliveryDetailsHaveFixedNamesAndNumbers(t *testing.T) {
	m := orderv1.File_platform_order_v1_order_proto.Services().ByName("OrderService").Methods().ByName("GetDeliveryDetails")
	if m == nil {
		t.Fatal("OrderService.GetDeliveryDetails is missing")
	}
	if m.Input().Name() != "GetDeliveryDetailsRequest" || m.Output().Name() != "GetDeliveryDetailsResponse" {
		t.Errorf("GetDeliveryDetails takes %s and answers %s", m.Input().Name(), m.Output().Name())
	}
	assertShape(t, "GetDeliveryDetailsRequest", messageFields(t, "GetDeliveryDetailsRequest"), map[int]string{
		1: "string order_id",
	})
	assertShape(t, "GetDeliveryDetailsResponse", messageFields(t, "GetDeliveryDetailsResponse"), map[int]string{
		1: "string recipient_name", 2: "string phone", 3: "string street", 4: "string ward_name",
		5: "Province province", 6: "bool erased", 7: "repeated DeliveryItem items",
	})
}

func TestDeliveryItemsCarryNoPrice(t *testing.T) {
	assertShape(t, "DeliveryItem", messageFields(t, "DeliveryItem"), map[int]string{
		1: "string title", 2: "string variant_name", 3: "int32 quantity",
	})
}
