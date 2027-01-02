package proto_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

const logistics = "platform.logistics.v1."

func fieldNames(t *testing.T, message string) []string {
	t.Helper()
	fields := contractMessage(t, message).Fields()
	out := make([]string, fields.Len())
	for i := range out {
		out[i] = string(fields.Get(i).Name())
	}
	return out
}

func enumValueNames(t *testing.T, name string) []string {
	t.Helper()
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	values := d.(protoreflect.EnumDescriptor).Values()
	out := make([]string, values.Len())
	for i := range out {
		out[i] = string(values.Get(i).Name())
	}
	return out
}

func prefixed(prefix string, names ...string) []string {
	out := []string{prefix + "UNSPECIFIED"}
	for _, name := range names {
		out = append(out, prefix+name)
	}
	return out
}

func TestLogisticsServiceHasTheSixCalls(t *testing.T) {
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(logistics + "LogisticsService")
	if err != nil {
		t.Fatal(err)
	}
	methods := d.(protoreflect.ServiceDescriptor).Methods()
	got := make([]string, methods.Len())
	for i := range got {
		got[i] = string(methods.Get(i).Name())
	}
	want := []string{"ListParcels", "GetParcel", "GetParcelStats", "MoveParcel", "MoveParcels", "GetTracking"}
	if !slices.Equal(got, want) {
		t.Errorf("methods = %v, want %v", got, want)
	}
}

func TestLogisticsFixedSets(t *testing.T) {
	for name, want := range map[string][]string{
		logistics + "ParcelState": prefixed("PARCEL_STATE_", "AWAITING_PICKUP", "PICKED_UP", "IN_TRANSIT", "OUT_FOR_DELIVERY",
			"DELIVERED", "DELIVERY_FAILED", "RETURNING", "RETURNED", "CANCELLED", "LOST", "DAMAGED"),
		logistics + "ParcelDirection": prefixed("PARCEL_DIRECTION_", "TO_BUYER", "TO_SHOP"),
		logistics + "ParcelReason":    prefixed("PARCEL_REASON_", "NO_ANSWER", "REFUSED", "WRONG_ADDRESS", "RESCHEDULED", "PICKUP_FAILED", "OTHER"),
		logistics + "MoveRefusal":     prefixed("MOVE_REFUSAL_", "VERSION_CHANGED", "MOVE_NOT_ALLOWED", "REASON_REQUIRED", "NOT_FOUND"),
		"platform.order.v1.CancelReason": prefixed("CANCEL_REASON_", "CHANGED_MIND", "WRONG_ITEM", "DAMAGED", "DELIVERY_DELAY", "OTHER",
			"PAYMENT_EXPIRED", "ADMIN_FORCE_FAIL", "SELLER_UNAVAILABLE", "PARCEL_RETURNED", "PARCEL_LOST", "PARCEL_DAMAGED", "PICKUP_FAILED", "WRONG_ADDRESS"),
	} {
		if got := enumValueNames(t, name); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}

func TestParcelAndItsEventsCarryNoPersonalText(t *testing.T) {
	for message, want := range map[string][]string{
		"Parcel": {"code", "direction", "order_id", "return_id", "buyer_id", "seller_id", "shop_id", "state", "version", "attempts",
			"from_province", "to_province", "amount_to_collect", "goods_value", "currency", "promised_at", "last_moved_at", "delivered_at", "allowed_moves"},
		"ParcelEvent": {"version", "state", "reason", "note", "occurred_at", "actor_id"},
		"ParcelMoved": {"code", "direction", "order_id", "return_id", "buyer_id", "seller_id", "state", "version", "reason", "attempts",
			"amount_to_collect", "currency", "occurred_at"},
		"Tracking":     {"code", "direction", "state", "attempts", "from_province", "to_province", "promised_at", "delivered_at", "steps"},
		"TrackingStep": {"state", "reason", "occurred_at"},
	} {
		if got := fieldNames(t, logistics+message); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", message, got, want)
		}
	}
}

func TestOrderCarriesWhatTheParcelNeeds(t *testing.T) {
	shipped := fieldNames(t, "platform.order.v1.OrderShipped")
	for _, want := range []string{"shop_id", "from_province", "to_province", "payment_method", "amount_to_collect", "goods_value", "currency", "promised_at"} {
		if !slices.Contains(shipped, want) {
			t.Errorf("OrderShipped has no %s", want)
		}
	}
	if !slices.Contains(fieldNames(t, "platform.order.v1.Order"), "delivered_at") {
		t.Error("Order has no delivered_at")
	}
}

func TestParcelNoticesHaveFixedNumbers(t *testing.T) {
	d, err := protoregistry.GlobalFiles.FindDescriptorByName("platform.notification.v1.NotificationCode")
	if err != nil {
		t.Fatal(err)
	}
	values := d.(protoreflect.EnumDescriptor).Values()
	for number, want := range map[protoreflect.EnumNumber]string{
		22: "PARCEL_OUT_FOR_DELIVERY_BUYER", 23: "PARCEL_DELIVERED_BUYER", 24: "PARCEL_DELIVERY_FAILED_BUYER",
		25: "PARCEL_RETURNING_BUYER", 26: "PARCEL_RETURNING_SELLER",
		27: "ORDER_ENDED_BY_DELIVERY_BUYER", 28: "ORDER_ENDED_BY_DELIVERY_SELLER",
	} {
		v := values.ByNumber(number)
		if v == nil || string(v.Name()) != "NOTIFICATION_CODE_"+want {
			t.Errorf("code %d is %v, want NOTIFICATION_CODE_%s", number, v, want)
		}
	}
}
