## MODIFIED Requirements

### Requirement: The edge collector truncates and scrubs every remaining free-text field

`POST /api/track` SHALL truncate to a rune cap and then pass through the same text scrubbing as `path` and `query` every beacon field copied into the `TrackingEvent` that is not already capped and scrubbed: `currency` (cap 8 runes), `coupon`, `itemCategory`, `itemListId` and `itemListName` (cap 128 runes each). `shippingTier` and `paymentType` SHALL be published only when they name a value of `ShippingTier` or `PaymentMethod` without its prefix, and be left empty otherwise. A value over its cap SHALL be truncated, not rejected: the beacon is still accepted and the other fields are unchanged. An email address or phone number in any of these fields SHALL be masked as in the existing scrubber. Ids, property keys and the existing caps are unchanged.

#### Scenario: A long coupon is truncated and not rejected
- **WHEN** a visitor posts a `purchase` beacon whose `coupon` is 5 000 characters
- **THEN** the response is 202 accepted 1 and the published `TrackingEvent.coupon` is exactly 128 characters
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackTruncatesFreeTextFields`

#### Scenario: An email in a free-text field is masked
- **WHEN** a visitor posts a beacon whose `itemListName` is "buyer a@example.com phone 0912345678" and whose `coupon` and `paymentType` carry the same text
- **THEN** none of the published fields contains the email address or the phone number
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackScrubsRemainingFreeTextFields`

#### Scenario: Currency is capped at 8 runes (boundary)
- **WHEN** a visitor posts beacons with `currency` "VND", an 8-character value and a 9-character value
- **THEN** the first two are published unchanged and the third is published truncated to 8 characters
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackCurrencyCapBoundary`

#### Scenario: Multi-byte text is truncated on a rune boundary
- **WHEN** a visitor posts a `coupon` of 200 Vietnamese characters
- **THEN** the published value is 128 characters and valid UTF-8
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackTruncatesOnRuneBoundary`

#### Scenario: Existing bounds and scrubbing are unchanged
- **WHEN** the existing bounds, scrubbing and mixed-batch tests run
- **THEN** they pass unchanged, and a beacon with a 129-character id is still dropped while the rest of its batch is accepted
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackBounds`
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackScrubsPublishedFields`
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackMixedBatchDropsOnlyInvalid`

#### Scenario: A checkout value outside the contract is left empty
- **WHEN** a visitor posts a `purchase` beacon with the payment type "1" or "cod" and the shipping tier "CARRIER_STANDARD", and another with "COD" and "FREE"
- **THEN** both events are published, the first with both fields empty and the second with both values
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_checkout_values_test.go` `TestTrackKeepsOnlyTheCheckoutValuesOfTheContract`, `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `a same-tick double click calls checkoutAction exactly once and tracks one purchase`
- **VERIFIED BY**: `contracts/platform/analytics/v1/checkout_values_contract_test.go` `TestShippingTierNamesTheTiersOfTheCheckout`
