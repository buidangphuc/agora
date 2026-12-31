## MODIFIED Requirements

### Requirement: Sender names come from the SDK upstream client as a read-only service principal

`UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be set in every ENV. The chat consumer SHALL resolve the sender name through `upstream.NewClient` connections to `shop` (`BatchGetShops`, by owner id) and `identity` (`GetPublicProfiles`), calling as service principal `service-notification` with exactly the scopes `shop.read` and `identity.read`. The pair of lookups SHALL be bounded to 2 s. WHEN there is no shop or no answer, or a lookup of a buyer is failed, late or empty, the name SHALL be empty and the notice SHALL have no `sender_name`. In every case the notification SHALL still be created. The service SHALL NOT start without the resolver and SHALL NOT log a "lookup disabled" state.

#### Scenario: A seller reply names the shop
- **WHEN** the sender is the thread's seller and `shop` returns the name "Nhà Sách An Nhiên"
- **THEN** the chat notification has `sender_name` "Nhà Sách An Nhiên"
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_SellerGetsShopName`

#### Scenario: Lookup failure still notifies
- **WHEN** both upstream calls return an error
- **THEN** the resolver returns an empty name for a seller and for a buyer, and the chat notification of a buyer is created without `sender_name`
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_LookupFailureYieldsNoPersonalName`; `notification` `internal/events` `TestChat_LookupFailureStillNotifies`

#### Scenario: The lookup carries the read-only service principal
- **WHEN** the resolver calls an upstream test server
- **THEN** the incoming metadata has `x-principal-id=service-notification`, `x-principal-type=service` and `x-principal-scopes=shop.read,identity.read`, whatever principal the consumer context had
- **VERIFIED BY**: `notification` `internal/names` `TestResolverSendsReadOnlyServicePrincipal`

#### Scenario: The resolver principal cannot use the per-user RPCs
- **WHEN** a client calls `ListNotifications` and `MarkAsRead` with the exact metadata the resolver sends (`x-principal-type=service`, scopes `shop.read,identity.read`)
- **THEN** both are denied with `PermissionDenied` and no row is read or changed
- **VERIFIED BY**: `notification` `internal/rpc` `TestResolverPrincipalDeniedOnPerUserRPCs`

#### Scenario: A slow upstream is cut at 2 seconds
- **WHEN** `shop` does not answer for 10 s
- **THEN** the resolver returns an empty name within 2.5 s
- **VERIFIED BY**: `notification` `internal/names` `TestResolverBoundedToTwoSeconds`

### Requirement: A seller is told about each moderation decision once

For a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` whose `moderation.decided_at` is newer than the stored one of
that listing, `notification` SHALL store that time in `listing_decision_seen` and SHALL create one `SYSTEM` notification for
`seller_id`, in the same transaction, with a link to `/seller/<listing id>/edit`. The notice SHALL have the code of the decision and the params `listing_id` and `listing_title`, and for a rejection or a ban `moderation_reason` as the typed `moderation.reason` of the event; the deprecated text `reason_code` SHALL NOT be read. A decision
with the reason `MODERATION_REASON_SELLER_ENFORCEMENT` SHALL be stored and SHALL NOT create a notification. Any other change of the listing SHALL NOT
create one. A decision without a `seller_id` SHALL be neither stored nor told. Notification preferences SHALL NOT be read, as for the low-stock notice. The stored time SHALL be deleted with the listing.

#### Scenario: Moderation: A banned listing sends its seller one notice
- **WHEN** an admin bans a listing with a reason
- **THEN** the seller has exactly one `SYSTEM` notification with the reason and a link to `/seller/<listing id>/edit`
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/listing_moderation.feature` `Moderation: A banned listing sends its seller one notice`; `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEachDecisionSendsTheSellerOneNotice`

#### Scenario: Decision notice: Approval, rejection and ban have their own text
- **WHEN** a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` and a first `decided_at` is consumed, for every value of `ModerationReason`
- **THEN** the seller gets the code of that decision, and a rejection or a ban carries the reason of the event, also an unspecified or unknown one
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
