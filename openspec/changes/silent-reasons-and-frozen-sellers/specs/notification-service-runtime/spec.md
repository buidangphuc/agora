## MODIFIED Requirements

### Requirement: A seller is told about each moderation decision once

For a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` whose `moderation.decided_at` is newer than the stored one of
that listing, `notification` SHALL store that time in `listing_decision_seen` and SHALL create one `SYSTEM` notification for
`seller_id`, in the same transaction, with a link to `/seller/<listing id>/edit`. A rejection or a ban SHALL name the reason in Vietnamese, read from
the typed `moderation.reason`; the deprecated text `reason_code` SHALL NOT be read. A decision
with the reason `MODERATION_REASON_SELLER_ENFORCEMENT` SHALL be stored and SHALL NOT create a notification. Any other change of the listing SHALL NOT
create one. A decision without a `seller_id` SHALL be neither stored nor told. Notification preferences SHALL NOT be read, as for the low-stock notice. The stored time SHALL be deleted with the listing.

#### Scenario: Moderation: A banned listing sends its seller one notice
- **WHEN** an admin bans a listing with a reason
- **THEN** the seller has exactly one `SYSTEM` notification with the text of the reason and a link to `/seller/<listing id>/edit`
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/listing_moderation.feature` `Moderation: A banned listing sends its seller one notice`; `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEachDecisionSendsTheSellerOneNotice`

#### Scenario: Decision notice: Approval, rejection and ban have their own text
- **WHEN** a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` and a first `decided_at` is consumed, for every value of `ModerationReason`
- **THEN** the seller gets the notice of that decision, a rejection or a ban names the reason in Vietnamese, and an unspecified or unknown value is shown as "Khác"
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEachDecisionSendsTheSellerOneNotice`

#### Scenario: Decision notice: The same decision is told once
- **WHEN** the event of a ban is delivered twice, comes again under another event id, comes again with a new price, and an older decision comes late
- **THEN** the seller has exactly one notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADecisionIsToldOnce`

#### Scenario: Decision notice: Every newer decision is told
- **WHEN** a listing is rejected, edited, approved, edited and banned
- **THEN** the seller has three notices, in that order, and none for the edits
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEveryNewerDecisionIsTold`

#### Scenario: Decision notice: A change without a decision sends nothing
- **WHEN** a listing is published without a moderation, held and released with its seller, or decided with the reason `MODERATION_REASON_SELLER_ENFORCEMENT`
- **THEN** no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestChangesWithoutADecisionSendNoNotice`

#### Scenario: Decision notice: A decision without a seller is not seen
- **WHEN** the event of a ban has no `seller_id`
- **THEN** no notification is created and no row of `listing_decision_seen` is stored
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADecisionWithoutASellerIsNotSeen`

#### Scenario: Decision notice: A hold after a decision repeats nothing
- **WHEN** an approved listing is held with its seller and then released
- **THEN** the seller still has the one notice of the approval
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestAHoldAfterADecisionRepeatsNothing`

#### Scenario: Decision notice: A deleted listing drops its seen decision
- **WHEN** the listing of a told decision is deleted
- **THEN** no row of `listing_decision_seen` is left for it and no notification is added
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADeletedListingDropsItsSeenDecision`

#### Scenario: Decision notice: A failed notice is sent on redelivery
- **WHEN** storing the notification fails and the event is delivered again
- **THEN** the first delivery leaves no seen decision and the second creates exactly one notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestAFailedNoticeIsSentOnRedelivery`

#### Scenario: Decision notice: The events of listing are understood
- **WHEN** each `ListingChanged` of the event file that `listing` proves it sends is consumed
- **THEN** only the approved, the rejected and the banned listing create a notice, one each
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestOnlyDecisionsOfTheSharedListingEventsSendANotice`
