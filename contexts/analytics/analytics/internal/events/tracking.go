package events

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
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
		ShippingTier:  wordOrText(te.GetDeliveryTier(), te.GetShippingTier()), //nolint:staticcheck
		PaymentType:   wordOrText(te.GetPaymentMethod(), te.GetPaymentType()), //nolint:staticcheck
		GaClientID:    gaClientID,

		ConsentVersion:         int(consent.GetVersion()),
		ConsentAnalytics:       consent.GetAnalytics(),
		ConsentMarketing:       consent.GetMarketing(),
		ConsentPersonalization: consent.GetPersonalization(),
	}, true, nil
}

func eventTypeName(t analyticsv1.EventType) warehouse.EventType {
	if word := enumtext.Of(t); word != "" {
		return warehouse.EventType(word)
	}
	return warehouse.EventUnspecified
}

func principalTypeName(t commonv1.PrincipalType) warehouse.PrincipalType {
	if word := enumtext.Of(t); word != "" {
		return warehouse.PrincipalType(word)
	}
	return warehouse.PrincipalUnspecified
}

func wordOrText[E enumtext.Enum](typed E, text string) string {
	if word := enumtext.Of(typed); word != "" {
		return strings.ToUpper(word)
	}
	return text
}
