## ADDED Requirements

### Requirement: The warehouse reads the typed payment method and delivery tier

`analytics` SHALL store the payment method and the delivery tier of a tracking event from the typed field, and from the deprecated text
when the typed field is unspecified, so that an event already on the topic keeps its row.

#### Scenario: Typed codes: The typed field is read and the text is the fallback
- **WHEN** a tracking event carries the typed field, or only the text
- **THEN** the stored word is the same
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/typed_tracking_test.go` `TestPaymentMethodAndDeliveryTierAreReadTypedWithTheTextAsFallback`

#### Scenario: Typed codes: An event without either field stores no word
- **WHEN** a tracking event carries neither the typed field nor the text
- **THEN** the row holds an empty payment method and delivery tier, not a guessed one
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/typed_tracking_test.go` `TestPaymentMethodAndDeliveryTierAreReadTypedWithTheTextAsFallback`

### Requirement: The collector sends the payment method and delivery tier typed

The edge collector SHALL set `payment_method` and `delivery_tier` from the beacon beside the deprecated `payment_type` and
`shipping_tier`. A word that names no value SHALL leave both forms empty.

#### Scenario: Typed codes: The beacon is sent typed beside the text
- **WHEN** a purchase beacon names a payment method and a delivery tier, or names a word that is no value
- **THEN** the event carries both forms of each known word, and neither form of an unknown one
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_typed_test.go` `TestTrackSendsThePaymentMethodAndDeliveryTierTypedBesideTheText`
