package proto_test

import (
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	_ "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
)

var fixedSetName = regexp.MustCompile(`(^|_)(status|state|type|kind|reason|reasons|reason_code|role|roles|decision|source|placement|step|surface|action|carrier)$`)

var textFieldsOfFixedSetNames = map[string]string{
	"analytics.v1.AiSurfaceRow.surface":                      "C4c types it: AI surface of the report",
	"analytics.v1.ChannelFunnelRow.source":                   "open text: the traffic source of a link, no fixed set",
	"analytics.v1.TrackingEvent.payment_type":                "C4c types it: name of a PaymentMethod value",
	"analytics.v1.TrackingTypeQuality.event_type":            "C4c types it: tracking event name",
	"audit.v1.AuditEvent.action":                             "held to the shared catalogue by the audit catalogue test",
	"audit.v1.AuditEvent.target_type":                        "held to the shared catalogue by the audit catalogue test",
	"audit.v1.QueryAuditLogRequest.action":                   "filter on a value of the audit catalogue",
	"audit.v1.QueryAuditLogRequest.target_type":              "filter on a value of the audit catalogue",
	"audit.v1.WriteAuditEventRequest.action":                 "held to the shared catalogue by the audit catalogue test",
	"audit.v1.WriteAuditEventRequest.target_type":            "held to the shared catalogue by the audit catalogue test",
	"engagement.v1.CreateDisputeRequest.reason":              "text the claimant typed",
	"engagement.v1.Dispute.reason":                           "text the claimant typed",
	"engagement.v1.HiddenReview.reason":                      "note the staff member typed",
	"engagement.v1.HideReviewRequest.reason":                 "note the staff member typed",
	"engagement.v1.UnhideReviewRequest.reason":               "note the staff member typed",
	"eval.v1.ResolveReviewItemRequest.reason":                "note the reviewer typed",
	"events.v1.EventEnvelope.type":                           "full message name, held by the event types test",
	"identity.v1.AdminUser.roles":                            "role names of the permission catalogue, left out of typed codes",
	"identity.v1.ExportMyDataResponse.content_type":          "MIME type, an open standard set",
	"identity.v1.RegisterRequest.role":                       "role name of the permission catalogue, left out of typed codes",
	"identity.v1.UserErased.roles":                           "role names of the permission catalogue, left out of typed codes",
	"listing.v1.GetImageUploadUrlRequest.content_type":       "MIME type, an open standard set",
	"order.v1.CancelOrderRequest.reason":                     "note the buyer typed; the code is reason_code",
	"order.v1.CreateReturnRequestRequest.reason":             "note the buyer typed; the code is reason_code",
	"order.v1.CreateShipmentRequest.carrier":                 "logistics wave 1 replaces the carrier strings",
	"order.v1.ForceFailSagaRequest.fail_step":                "C3 types it: saga step",
	"order.v1.GetSagaStateResponse.compensation_reason":      "C5 types it: saga detail written by order",
	"order.v1.GetSagaStateResponse.current_step":             "C3 types it: saga step",
	"order.v1.OrderReturn.reason":                            "note the buyer typed; the code is reason_code",
	"order.v1.OrderShipped.carrier":                          "logistics wave 1 replaces the carrier strings",
	"order.v1.Shipment.carrier":                              "logistics wave 1 replaces the carrier strings",
	"payment.v1.HandleProviderCallbackResponse.content_type": "money design (M-steps), which owns payment.proto: MIME type",
	"payment.v1.PaymentRefund.reason":                        "money design (M-steps), which owns payment.proto: refund reason",
	"payment.v1.PayoutRequest.resolution_reason":             "money design (M-steps), which owns payment.proto: staff note on a payout",
	"payment.v1.RefundPaymentRequest.reason":                 "money design (M-steps), which owns payment.proto: refund reason",
	"payment.v1.ResolvePayoutRequest.reason":                 "money design (M-steps), which owns payment.proto: staff note on a payout",
	"shop.v1.GetShopImageUploadUrlRequest.content_type":      "MIME type, an open standard set",
	"shop.v1.SetShopSuspensionRequest.reason":                "note the staff member typed",
	"shop.v1.Shop.suspend_reason":                            "note the staff member typed",
	"verification.v1.CreateKycUploadUrlRequest.content_type": "MIME type, an open standard set",
}

func contractMessages(t *testing.T) []protoreflect.MessageDescriptor {
	t.Helper()
	var out []protoreflect.MessageDescriptor
	var add func(protoreflect.MessageDescriptors)
	add = func(ms protoreflect.MessageDescriptors) {
		for i := range ms.Len() {
			if m := ms.Get(i); !m.IsMapEntry() {
				out = append(out, m)
				add(m.Messages())
			}
		}
	}
	err := filepath.WalkDir("platform", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return err
		}
		file, err := protoregistry.GlobalFiles.FindFileByPath(filepath.ToSlash(path))
		if err != nil {
			t.Errorf("%s is not registered in this test binary: %v", path, err)
			return nil
		}
		add(file.Messages())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAFixedSetDoesNotTravelAsText(t *testing.T) {
	found := map[string]bool{}
	for _, m := range contractMessages(t) {
		fields := m.Fields()
		for i := range fields.Len() {
			f := fields.Get(i)
			o, _ := f.Options().(*descriptorpb.FieldOptions)
			if f.Kind() != protoreflect.StringKind || o.GetDeprecated() || !fixedSetName.MatchString(string(f.Name())) {
				continue
			}
			name := strings.TrimPrefix(string(f.FullName()), "platform.")
			found[name] = true
			if textFieldsOfFixedSetNames[name] == "" {
				t.Errorf("%s is text: give it an enum, or list it in textFieldsOfFixedSetNames with a reason", name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(textFieldsOfFixedSetNames)) {
		if !found[name] {
			t.Errorf("%s is listed but is gone, deprecated or typed: remove it from textFieldsOfFixedSetNames", name)
		}
	}
}
