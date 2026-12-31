package proto_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func TestTextsLeaveTheServicesAsFields(t *testing.T) {
	for _, row := range []struct {
		message, field string
		number         protoreflect.FieldNumber
		kind           protoreflect.Kind
		set            string
		optional       bool
		repeated       bool
	}{
		{"platform.notification.v1.NotificationParams", "message_excerpt", 14, protoreflect.StringKind, "", true, false},
		{"platform.notification.v1.NotificationParams", "sender_erased", 15, protoreflect.BoolKind, "", true, false},
		{"platform.notification.v1.NotificationParams", "parcel_reason", 16, protoreflect.EnumKind, "platform.logistics.v1.ParcelReason", true, false},
		{"platform.notification.v1.NotificationParams", "cancel_reason", 17, protoreflect.EnumKind, "platform.order.v1.CancelReason", true, false},
		{"platform.chat.v1.ListQuickRepliesResponse", "replies", 2, protoreflect.EnumKind, "platform.chat.v1.QuickReply", false, true},
		{"platform.chat.v1.ChatMessage", "erased", 12, protoreflect.BoolKind, "", false, false},
		{"platform.chat.v1.ChatThread", "last_message_erased", 13, protoreflect.BoolKind, "", false, false},
		{"platform.engagement.v1.Review", "author_erased", 13, protoreflect.BoolKind, "", false, false},
		{"platform.promotion.v1.Plan", "limits", 6, protoreflect.MessageKind, "platform.promotion.v1.PlanLimits", false, false},
	} {
		t.Run(row.message+"."+row.field, func(t *testing.T) {
			f := contractMessage(t, row.message).Fields().ByName(protoreflect.Name(row.field))
			if f == nil {
				t.Fatalf("no field %s", row.field)
			}
			if f.Number() != row.number || f.Kind() != row.kind {
				t.Errorf("number %d kind %v, want %d %v", f.Number(), f.Kind(), row.number, row.kind)
			}
			if f.HasOptionalKeyword() != row.optional || f.IsList() != row.repeated {
				t.Errorf("optional %v repeated %v, want %v %v", f.HasOptionalKeyword(), f.IsList(), row.optional, row.repeated)
			}
			var set protoreflect.FullName
			switch {
			case f.Enum() != nil:
				set = f.Enum().FullName()
			case f.Message() != nil:
				set = f.Message().FullName()
			}
			if string(set) != row.set {
				t.Errorf("type %q, want %q", set, row.set)
			}
		})
	}
}

func TestQuickRepliesAreAFixedSet(t *testing.T) {
	d, err := protoregistry.GlobalFiles.FindDescriptorByName("platform.chat.v1.QuickReply")
	if err != nil {
		t.Fatal(err)
	}
	values := d.(protoreflect.EnumDescriptor).Values()
	var got []protoreflect.Name
	for i := 0; i < values.Len(); i++ {
		got = append(got, values.Get(i).Name())
	}
	want := []protoreflect.Name{
		"QUICK_REPLY_UNSPECIFIED", "QUICK_REPLY_IN_STOCK", "QUICK_REPLY_MORE_PHOTOS",
		"QUICK_REPLY_VIEW_IN_PERSON", "QUICK_REPLY_LEAVE_PHONE",
	}
	if !slices.Equal(got, want) {
		t.Errorf("values %v, want %v", got, want)
	}
}
