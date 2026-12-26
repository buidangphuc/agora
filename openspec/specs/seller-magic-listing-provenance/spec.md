# seller-magic-listing-provenance Specification

## Purpose
Defines how seller Magic Listing interaction beacons carry the `request_id` and `model_version` returned by ai.

## Requirements

### Requirement: Magic Listing beacons carry AI provenance
The seller app SHALL map `request_id` and `model_version` from `MagicListingResponse` into the Magic Listing view model and SHALL send them as `impressionId` and `modelVersion` on the item of every `ai_interaction` beacon for that suggestion (`shown`, `accepted`), keeping `properties` exactly `surface` and `action`.

#### Scenario: Shown beacon carries provenance
- **WHEN** the seller generates a Magic Listing suggestion and ai returns `request_id` R and `model_version` M
- **THEN** one `ai_interaction` beacon with `properties` `{surface: "magic_listing", action: "shown"}` is queued with `impressionId` R and `modelVersion` M
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` "shown beacon carries request id and model version"

#### Scenario: Accepted beacon reuses the same provenance
- **WHEN** the seller applies a field of the suggestion shown with `request_id` R and `model_version` M
- **THEN** the `accepted` beacon carries `impressionId` R and `modelVersion` M and the listing id when the form has one
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` "accepted beacon reuses the shown provenance"

#### Scenario: Create form has no listing yet
- **WHEN** a suggestion is generated on the create form where no listing id exists
- **THEN** the beacon item has an empty `itemId` and still carries `impressionId` and `modelVersion`
- **VERIFIED BY**: `apps/seller/src/lib/analytics/ai.test.ts` "provenance without a listing id"

#### Scenario: Beacon properties stay allowlisted
- **WHEN** provenance is attached to a beacon
- **THEN** `properties` contains exactly the keys `surface` and `action` and none of the suggestion text, `request_id` or `model_version`
- **VERIFIED BY**: `apps/seller/src/lib/analytics/ai.test.ts` "provenance never enters properties"

#### Scenario: Provenance reaches the warehouse
- **WHEN** a seller generates a Magic Listing suggestion on the stack with ai on the mock backend
- **THEN** the stored `ai_interaction` event has `model_version` equal to the response `model_version` and a non-empty `impression_id`
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `shown beacon carries request id and model version`; `edge/gateway/internal/edge/collector_contract_test.go` `TestTrackAcceptsEveryBrowserBeaconWithEveryField`; `edge/gateway/internal/events/publisher_test.go` `TestKafkaPublisherPutsTheSignedInUserIntoTheEnvelope`; `contexts/analytics/analytics/internal/events/warehouse_rows_test.go` `TestAnAiInteractionKeepsItsProvenanceInTheWarehouse`

### Requirement: Missing provenance is omitted, not invented
The seller app SHALL omit `impressionId` and `modelVersion` from the beacon when `request_id` or `model_version` is an empty string, and SHALL NOT substitute a placeholder or a client-generated id.

#### Scenario: Older ai returns no provenance
- **WHEN** `MagicListing` returns empty `request_id` and `model_version`
- **THEN** the beacon has no `impressionId` and no `modelVersion` key and the suggestion is still shown
- **VERIFIED BY**: `apps/seller/src/lib/analytics/ai.test.ts` "empty provenance is omitted"

#### Scenario: Tracker failure never breaks the action
- **WHEN** queuing the beacon throws
- **THEN** the suggestion is still shown and "Áp dụng" still fills the form
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` "tracker failure does not break the assist"

#### Scenario: AI failure sends no beacon
- **WHEN** `magicListingAction` fails
- **THEN** no `shown` beacon is queued and the error Alert with "Thử lại" is shown
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` "failed suggestion sends no beacon"

#### Scenario: Suggestion never overwrites the form on its own
- **WHEN** a suggestion with provenance arrives while the seller has typed their own title
- **THEN** no form field changes until the seller activates "Áp dụng"
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` "never overwrites the form on its own"
