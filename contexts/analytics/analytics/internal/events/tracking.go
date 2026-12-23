package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

// TrackingEventType is the EventEnvelope.Type discriminator this worker acts on.
// Any other type is skipped (spec: "Non-tracking envelopes are ignored").
const TrackingEventType = "platform.analytics.v1.TrackingEvent"

// RecordFromEnvelope decodes one Kafka record value: it unmarshals the
// EventEnvelope, skips it (ok=false) when it is not a TrackingEvent, and
// otherwise unmarshals the payload and maps envelope + TrackingEvent into a
// driver-neutral warehouse.TrackingRecord. A malformed envelope/payload is a
// real error (returned); a well-formed non-tracking envelope is a clean skip.
func RecordFromEnvelope(value []byte) (rec *warehouse.TrackingRecord, ok bool, err error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return nil, false, fmt.Errorf("unmarshal envelope: %w", err)
	}
	if env.GetType() != TrackingEventType {
		return nil, false, nil // not ours; skip without error
	}
	var te analyticsv1.TrackingEvent
	if err := proto.Unmarshal(env.GetPayload(), &te); err != nil {
		return nil, false, fmt.Errorf("unmarshal TrackingEvent: %w", err)
	}

	principal := env.GetPrincipal()
	consent := te.GetConsent()
	gaClientID := te.GetGaClientId()
	if consent == nil || !consent.GetAnalytics() {
		gaClientID = "" // no analytics consent: never persist the client id
	}
	return &warehouse.TrackingRecord{
		EventID:       env.GetEventId(),
		EventType:     eventTypeName(te.GetEventType()),
		ListingID:     te.GetListingId(),
		SessionID:     te.GetSessionId(),
		AnonymousID:   te.GetAnonymousId(),
		PagePath:      te.GetPagePath(),
		Referrer:      te.GetReferrer(),
		Position:      te.GetPosition(),
		SearchQuery:   te.GetSearchQuery(),
		OccurredAt:    env.GetOccurredAt().AsTime().UTC(),
		PrincipalID:   principal.GetId(),
		PrincipalType: principalTypeName(principal.GetType()),
		Properties:    te.GetProperties(),
		PlacementID:   te.GetPlacementId(),
		ImpressionID:  te.GetImpressionId(),
		ModelVersion:  te.GetModelVersion(),
		Currency:      te.GetCurrency(),
		Value:         te.GetValue(),
		Price:         te.GetPrice(),
		Quantity:      te.GetQuantity(),
		TransactionID: te.GetTransactionId(),
		Coupon:        te.GetCoupon(),
		ItemCategory:  te.GetItemCategory(),
		ItemListID:    te.GetItemListId(),
		ItemListName:  te.GetItemListName(),
		EventGroupID:  te.GetEventGroupId(),
		ShippingTier:  te.GetShippingTier(),
		PaymentType:   te.GetPaymentType(),
		GaClientID:    gaClientID,

		ConsentVersion:         int(consent.GetVersion()),
		ConsentAnalytics:       consent.GetAnalytics(),
		ConsentMarketing:       consent.GetMarketing(),
		ConsentPersonalization: consent.GetPersonalization(),
	}, true, nil
}

// eventTypeName normalizes the EventType enum to a compact lowercase name that
// is stable across DuckDB and BigQuery (stored as a STRING column).
func eventTypeName(t analyticsv1.EventType) string {
	switch t {
	case analyticsv1.EventType_EVENT_TYPE_SIGN_UP:
		return "sign_up"
	case analyticsv1.EventType_EVENT_TYPE_LOGIN:
		return "login"
	case analyticsv1.EventType_EVENT_TYPE_FOLLOW_SELLER:
		return "follow_seller"
	case analyticsv1.EventType_EVENT_TYPE_REFERRAL_REDEEM:
		return "referral_redeem"
	case analyticsv1.EventType_EVENT_TYPE_DAILY_CHECK_IN:
		return "daily_check_in"
	case analyticsv1.EventType_EVENT_TYPE_ALERT_SUBSCRIBE:
		return "alert_subscribe"
	case analyticsv1.EventType_EVENT_TYPE_EXPERIMENT_EXPOSURE:
		return "experiment_exposure"
	case analyticsv1.EventType_EVENT_TYPE_AI_INTERACTION:
		return "ai_interaction"
	case analyticsv1.EventType_EVENT_TYPE_VIEW:
		return "view"
	case analyticsv1.EventType_EVENT_TYPE_CLICK:
		return "click"
	case analyticsv1.EventType_EVENT_TYPE_ADD_TO_CART:
		return "add_to_cart"
	case analyticsv1.EventType_EVENT_TYPE_IMPRESSION:
		return "impression"
	case analyticsv1.EventType_EVENT_TYPE_REMOVE_FROM_CART:
		return "remove_from_cart"
	case analyticsv1.EventType_EVENT_TYPE_BEGIN_CHECKOUT:
		return "begin_checkout"
	case analyticsv1.EventType_EVENT_TYPE_APPLY_PROMOTION:
		return "apply_promotion"
	case analyticsv1.EventType_EVENT_TYPE_SEARCH_FILTER:
		return "search_filter"
	case analyticsv1.EventType_EVENT_TYPE_FAVORITE:
		return "favorite"
	case analyticsv1.EventType_EVENT_TYPE_SHARE:
		return "share"
	case analyticsv1.EventType_EVENT_TYPE_VIEW_CART:
		return "view_cart"
	case analyticsv1.EventType_EVENT_TYPE_ADD_SHIPPING_INFO:
		return "add_shipping_info"
	case analyticsv1.EventType_EVENT_TYPE_ADD_PAYMENT_INFO:
		return "add_payment_info"
	case analyticsv1.EventType_EVENT_TYPE_PURCHASE:
		return "purchase"
	default:
		return "unspecified"
	}
}

// principalTypeName normalizes the PrincipalType enum to a lowercase name.
func principalTypeName(t commonv1.PrincipalType) string {
	switch t {
	case commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS:
		return "anonymous"
	case commonv1.PrincipalType_PRINCIPAL_TYPE_USER:
		return "user"
	case commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE:
		return "service"
	default:
		return "unspecified"
	}
}
