# edge-tracking-collector Specification

## Purpose
The gateway tracking collector accepts the activation, loop and AI interaction beacon types and enforces their payload allowlists.

## Requirements

### Requirement: The edge collector accepts the activation and loop beacon types

`POST /api/track` SHALL accept the beacon `type` values `sign_up`, `login`, `follow_seller`, `referral_redeem`, `daily_check_in` and `alert_subscribe` and SHALL publish each as a `TrackingEvent` on `analytics.events` with the matching `EventType` (`EVENT_TYPE_SIGN_UP`, `EVENT_TYPE_LOGIN`, `EVENT_TYPE_FOLLOW_SELLER`, `EVENT_TYPE_REFERRAL_REDEEM`, `EVENT_TYPE_DAILY_CHECK_IN`, `EVENT_TYPE_ALERT_SUBSCRIBE`). The beacon properties SHALL be carried to the event after the existing text scrubbing, and the envelope principal SHALL come from the edge-resolved `session` cookie. Type matching SHALL stay case-insensitive and whitespace-trimmed as for existing types.

#### Scenario: Loop intake: each activation and loop beacon becomes a tracking event
- **WHEN** a visitor posts a beacon of type `sign_up`, `login`, `follow_seller`, `referral_redeem`, `daily_check_in` or `alert_subscribe` (one run per type) with a unique marker in `sessionId`
- **THEN** the response is 202 with accepted 1 and exactly one EventEnvelope whose TrackingEvent has the matching `EventType` and that `sessionId` reaches `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventTypes`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventTypes`

#### Scenario: Loop intake: properties of a loop beacon reach the event
- **WHEN** a visitor posts a `follow_seller` beacon with properties `seller_id` = "seller-42" and a `daily_check_in` beacon with property `streak` = "7"
- **THEN** the published TrackingEvents carry exactly those properties unchanged
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventProperties`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventProperties`

#### Scenario: Loop intake: the envelope principal is the signed-in buyer
- **WHEN** a signed-in buyer's browser posts a `login` beacon carrying the `session` cookie and a body property `userId` = "someone-else"
- **THEN** the published EventEnvelope principal has type user and the buyer's id, not "someone-else"
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventPrincipalFromCookie`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventPrincipalFromCookie`

#### Scenario: Loop intake: an anonymous caller is attributed to the anonymous principal
- **WHEN** an anonymous visitor with no `session` cookie posts a `sign_up` beacon
- **THEN** the response is 202 and the published EventEnvelope principal is of type anonymous
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventAnonymousPrincipal`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventAnonymousPrincipal`

#### Scenario: Loop intake: free text in a loop property is scrubbed
- **WHEN** a visitor posts a `follow_seller` beacon whose `seller_id` property contains an email address
- **THEN** the published property value does not contain the email address
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventScrubsProperties`

#### Scenario: Loop intake: an oversized loop property is rejected
- **WHEN** a visitor posts a `referral_redeem` beacon with a property value of 257 characters
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **AND** a `referral_redeem` beacon with a 256-character value, or with 20 property keys, is accepted (202, accepted 1), while one with 21 property keys is answered 400 with nothing published
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackLoopEventBounds`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventBounds`

#### Scenario: Loop intake: existing beacon types are unchanged
- **WHEN** a visitor posts beacons of type `view`, `share`, `favorite` and the alias `select_item`
- **THEN** they are published as `EVENT_TYPE_VIEW`, `EVENT_TYPE_SHARE`, `EVENT_TYPE_FAVORITE` and `EVENT_TYPE_CLICK`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackExistingTypesUnchanged`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackExistingTypesUnchanged`

#### Scenario: Loop intake: an unknown type is still rejected
- **WHEN** a visitor posts a single beacon of type `teleport`
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackUnknownTypeStillRejected`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackUnknownTypeStillRejected`

### Requirement: The edge collector enforces the AI interaction allowlists

`POST /api/track` SHALL accept the beacon `type` `ai_interaction` and publish it with `EventType` `EVENT_TYPE_AI_INTERACTION` only when `properties.surface` is exactly one of `assistant`, `chat_copilot`, `magic_listing`, `review_summary` and `properties.action` is exactly one of `shown`, `accepted`, `edited`, `dismissed`. Matching SHALL be case-sensitive without trimming. A beacon with a missing or out-of-allowlist `surface` or `action` SHALL be dropped; a body with no valid beacon SHALL be answered 400 and nothing SHALL be published. An `ai_interaction` beacon whose `properties` contain any key other than exactly `surface` and `action` SHALL be dropped. Other beacons in a batch SHALL be judged independently (202 with `accepted`/`dropped` counts).

#### Scenario: Loop intake: a valid AI interaction becomes a tracking event
- **WHEN** a visitor posts an `ai_interaction` beacon with surface `assistant`, action `accepted` and `listingId` "lst-1"
- **THEN** one TrackingEvent with `EventType` `EVENT_TYPE_AI_INTERACTION`, listing id "lst-1" and properties surface `assistant` and action `accepted` reaches `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionAccepted`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionAccepted`

#### Scenario: Loop intake: every allowlisted surface and action pair is accepted
- **WHEN** a visitor posts one `ai_interaction` beacon for each of the 4 surfaces crossed with each of the 4 actions, in batches of at most 100 beacons (`maxBatchItems`)
- **THEN** every response is 202 with dropped 0 and the accepted counts sum to 16
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionAllowlistMatrix`

#### Scenario: Loop intake: an AI interaction with a surface outside the allowlist is rejected
- **WHEN** a visitor posts a single `ai_interaction` beacon with surface `search_bar` and action `shown`
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionBadSurface`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionTypeCasingValidated`

#### Scenario: Loop intake: an AI interaction with an action outside the allowlist is rejected
- **WHEN** a visitor posts a single `ai_interaction` beacon with surface `assistant` and action `typed_a_prompt`
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionBadAction`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionExactMatch`

#### Scenario: Loop intake: an AI interaction missing surface or action is rejected
- **WHEN** a visitor posts a single `ai_interaction` beacon with no properties, then one with only `surface` set, then one with only `action` set
- **THEN** each response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionMissingProperties`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionMissingProperties`

#### Scenario: Loop intake: AI allowlist matching is exact
- **WHEN** a visitor posts single `ai_interaction` beacons with surface `Assistant`, surface `assistant ` (trailing space) and action `SHOWN`
- **THEN** each response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionExactMatch`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionExactMatch`

#### Scenario: Loop intake: an invalid AI beacon does not drop the valid ones in a batch
- **WHEN** a visitor posts a batch of one valid `ai_interaction` beacon (`review_summary`, `shown`) and one with surface `free_text`
- **THEN** the response is 202 with accepted 1 and dropped 1, and only the valid beacon reaches `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionBatchIndependent`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionBatchIndependent`

#### Scenario: Loop intake: an AI interaction is attributed by the cookie not by the body
- **WHEN** an anonymous visitor posts a valid `ai_interaction` beacon
- **THEN** the response is 202 and the published EventEnvelope principal is of type anonymous
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionAnonymous`

#### Scenario: Loop intake: an AI interaction with an extra property key is rejected
- **WHEN** a visitor posts a single `ai_interaction` beacon with surface `assistant`, action `shown` and an additional property `prompt` = "hello"
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionExtraKeyRejected`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionExtraKeyRejected`

#### Scenario: Loop intake: an extra-key AI beacon in a batch is dropped and counted
- **WHEN** a visitor posts a batch of one valid `ai_interaction` beacon (`assistant`, `shown`) and one with the same surface and action plus a property `note`
- **THEN** the response is 202 with accepted 1 and dropped 1, and only the valid beacon reaches `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionExtraKeyBatch`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionExtraKeyBatch`

#### Scenario: Loop intake: an AI beacon type with odd casing is still validated
- **WHEN** a visitor posts a single beacon of type " AI_Interaction " with surface `search_bar` and action `shown`
- **THEN** the response is 400 and nothing is published to `analytics.events`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackAIInteractionTypeCasingValidated`
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackAIInteractionTypeCasingValidated`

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
- **WHEN** a purchase beacon names a payment method and a delivery tier
- **THEN** the event carries both forms of each word
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_typed_test.go` `TestTrackSendsThePaymentMethodAndDeliveryTierTypedBesideTheText`

#### Scenario: Typed codes: An invalid word is sent in neither form
- **WHEN** a beacon names a payment method or a delivery tier that is not a value
- **THEN** the event does not carry it, neither typed nor as text
- **VERIFIED BY**: `edge/gateway/internal/edge/collector_typed_test.go` `TestTrackSendsThePaymentMethodAndDeliveryTierTypedBesideTheText`
