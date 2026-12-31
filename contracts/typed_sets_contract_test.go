package proto_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

func contractMessage(t *testing.T, name string) protoreflect.MessageDescriptor {
	t.Helper()
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, ok := d.(protoreflect.MessageDescriptor)
	if !ok {
		t.Fatalf("%s is not a message", name)
	}
	return m
}

func TestAFixedSetIsAnEnumAndItsTextFieldIsDeprecated(t *testing.T) {
	const (
		listing      = "platform.listing.v1."
		engagement   = "platform.engagement.v1."
		verification = "platform.verification.v1."
		sharing      = "platform.sharing.v1."
		order        = "platform.order.v1."
		payment      = "platform.payment.v1."
		promotion    = "platform.promotion.v1."
		identity     = "platform.identity.v1."
		analytics    = "platform.analytics.v1."
		referral     = "platform.referral.v1."
		ai           = "platform.ai.v1."
	)
	for _, row := range []struct{ message, text, typed, set string }{
		{promotion + "ValidateAndReserveResponse", "reason", "refusal", promotion + "VoucherRefusal"},
		{order + "VoucherQuote", "reason", "refusal", promotion + "VoucherRefusal"},
		{promotion + "GetEntitlementsResponse", "limits", "plan_limits", promotion + "PlanLimits"},
		{order + "SagaStep", "name", "kind", order + "SagaStepKind"},
		{order + "SagaStep", "status", "step_status", order + "SagaStepStatus"},
		{payment + "WalletEntry", "type", "entry_type", payment + "WalletTransactionType"},
		{payment + "WalletEntry", "status", "entry_status", payment + "WalletEntryStatus"},
		{listing + "ModerateListingRequest", "reason_code", "reason", listing + "ModerationReason"},
		{listing + "ModerationInfo", "reason_code", "reason", listing + "ModerationReason"},
		{listing + "ModerationInfo", "screen_flags", "flags", listing + "ScreenFlag"},
		{"platform.ai.v1.ScreenListingResponse", "labels", "reasons", listing + "ModerationReason"},
		{engagement + "Report", "reason_code", "reason", listing + "ModerationReason"},
		{engagement + "CreateReportRequest", "reason_code", "reason", listing + "ModerationReason"},
		{verification + "SubmitKycRequest", "doc_type", "document_type", verification + "KycDocumentType"},
		{verification + "KycSubmission", "doc_type", "document_type", verification + "KycDocumentType"},
		{verification + "KycSubmission", "reason_code", "reject_reason", verification + "KycRejectReason"},
		{verification + "ReviewKycRequest", "reason_code", "reject_reason", verification + "KycRejectReason"},
		{verification + "GetVerificationStatusResponse", "reject_reason_code", "reject_reason", verification + "KycRejectReason"},
		{sharing + "CreateShareLinkRequest", "target_type", "target_kind", sharing + "ShareTargetType"},
		{sharing + "ResolveShareLinkResponse", "target_type", "target_kind", sharing + "ShareTargetType"},
		{promotion + "ReserveFlashSaleStockResponse", "reason", "refusal", promotion + "FlashSaleRefusal"},
		{promotion + "ListSponsoredSlotsRequest", "placement", "ad_placement", promotion + "AdPlacement"},
		{identity + "AdminUser", "status_reason", "status_change_reason", identity + "UserStatusReason"},
		{identity + "SetUserStatusRequest", "reason_code", "reason", identity + "UserStatusReason"},
		{identity + "UserStatusChanged", "reason_code", "reason", identity + "UserStatusReason"},
		{identity + "ConsentRecord", "source", "consent_source", identity + "ConsentSource"},
		{verification + "ReviewKycRequest", "decision", "review_decision", verification + "KycDecision"},
		{analytics + "GetTrackingQualityReportResponse", "status", "health", analytics + "TrackingHealth"},
		{analytics + "GetTrackingQualityReportResponse", "reasons", "issues", analytics + "TrackingIssue"},
		{analytics + "TrackingTypeQuality", "event_type", "tracked_type", analytics + "EventType"},
		{analytics + "AiSurfaceRow", "surface", "ai_surface", analytics + "AiSurface"},
		{analytics + "TrackingEvent", "payment_type", "payment_method", payment + "PaymentMethod"},
		{analytics + "TrackingEvent", "shipping_tier", "delivery_tier", analytics + "ShippingTier"},
		{listing + "ListListingsRequest", "status", "status_filter", listing + "ListingStatus"},
		{referral + "ReferralReward", "reason", "reward_reason", referral + "ReferralRewardReason"},
		{ai + "SummarizeReviewsResponse", "sentiment", "review_sentiment", ai + "ReviewSentiment"},
	} {
		t.Run(row.message+"."+row.typed, func(t *testing.T) {
			fields := contractMessage(t, row.message).Fields()
			text := fields.ByName(protoreflect.Name(row.text))
			if text == nil {
				t.Fatalf("%s is gone", row.text)
			}
			if o, _ := text.Options().(*descriptorpb.FieldOptions); !o.GetDeprecated() {
				t.Errorf("%s is not deprecated", row.text)
			}
			typed := fields.ByName(protoreflect.Name(row.typed))
			if typed == nil {
				t.Fatalf("no field %s", row.typed)
			}
			var got protoreflect.FullName
			switch {
			case typed.Enum() != nil:
				got = typed.Enum().FullName()
			case typed.Message() != nil:
				got = typed.Message().FullName()
			}
			if string(got) != row.set {
				t.Errorf("%s has type %q, want %s", row.typed, got, row.set)
			}
		})
	}
}
