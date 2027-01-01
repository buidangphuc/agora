package orderv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheOldShipmentIsGone(t *testing.T) {
	file := orderv1.File_platform_order_v1_order_proto
	service := file.Services().ByName("OrderService")
	for _, rpc := range []protoreflect.Name{"CreateShipment", "GetShipmentTracking"} {
		if service.Methods().ByName(rpc) != nil {
			t.Errorf("OrderService still has %s", rpc)
		}
	}
	for _, message := range []protoreflect.Name{
		"ShipmentCheckpoint", "Shipment", "CreateShipmentRequest", "CreateShipmentResponse",
		"GetShipmentTrackingRequest", "GetShipmentTrackingResponse",
	} {
		if file.Messages().ByName(message) != nil {
			t.Errorf("%s is still in the contract", message)
		}
	}
	if file.Enums().ByName("ShipmentStatus") != nil {
		t.Error("ShipmentStatus is still in the contract")
	}
	for _, gone := range []struct {
		message protoreflect.MessageDescriptor
		number  protoreflect.FieldNumber
		name    protoreflect.Name
	}{
		{file.Messages().ByName("UpdateOrderStatusRequest"), 3, "tracking_number"},
		{file.Messages().ByName("OrderShipped"), 4, "carrier"},
		{notificationv1.File_platform_notification_v1_notification_proto.Messages().ByName("NotificationParams"), 6, "carrier_name"},
	} {
		if gone.message.Fields().ByNumber(gone.number) != nil || gone.message.Fields().ByName(gone.name) != nil {
			t.Errorf("%s still has %d %s", gone.message.Name(), gone.number, gone.name)
		}
		if !gone.message.ReservedRanges().Has(gone.number) || !gone.message.ReservedNames().Has(gone.name) {
			t.Errorf("%s does not reserve %d %s", gone.message.Name(), gone.number, gone.name)
		}
	}
}
