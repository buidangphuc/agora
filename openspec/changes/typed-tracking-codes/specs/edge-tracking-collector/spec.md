## ADDED Requirements

### Requirement: The warehouse reads the typed payment method and delivery tier

`analytics` SHALL store the payment method and the delivery tier of a tracking event from the typed field, and from the deprecated text
when the typed field is unspecified, so that an event already on the topic keeps its row.

#### Scenario: Typed codes: The typed field is read and the text is the fallback
- **WHEN** a tracking event carries the typed field, or only the text
- **THEN** the stored word is the same
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/typed_tracking_test.go` `TestPaymentMethodAndDeliveryTierAreReadTypedWithTheTextAsFallback`
