# shop-selling-rules Specification

## Purpose
When a listing may be on sale, and what closing a shop, suspending it and a ban of its owner do together.

## Requirements

### Requirement: One decision says whether a seller may sell

`listing` SHALL decide in one function, inside the write transaction and after the lock of the seller, whether listings of a seller may be `published`. The account blocks when the last applied status event holds it; the shop blocks when the copy of the shop is missing or its status is not active. When both block, the account is the reason. Every write that can lead to `published` SHALL ask it: create, update by the owner, approval by staff, and the return of held listings.

#### Scenario: Selling rule: Publish and close at the same moment
- **WHEN** 20 drafts are published while the shop is being closed, repeated 10 times
- **THEN** afterwards no listing of the seller is `published`, and a publish that comes too late fails
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestPublishAndCloseLeaveNothingOnSale`

#### Scenario: Selling rule: Approve and close at the same moment
- **WHEN** staff approve waiting listings while the shop is being closed
- **THEN** afterwards no listing of the seller is `published`, and each approved one is `held` with the prior status `published`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestApproveAndCloseLeaveNothingOnSale`

### Requirement: A shop that is not active stops its products

WHEN a newer `ShopChanged` makes a shop closed or suspended, `listing` SHALL in the transaction that writes the copy set every `published` listing of the owner to `held`, keep `published` as its prior status, set the reason `shop_not_active` and write one `ListingChanged(UPDATED)` per changed listing. A `pending_review` listing SHALL stay in the queue of staff. Drafts, rejected and banned listings SHALL stay as they are. WHEN the shop becomes active and the account is not held, every held listing with a prior status SHALL return to it. The look-up of an unknown shop SHALL do the same as the event. The number of listings SHALL have no upper limit.

#### Scenario: Shop hold: Close and reopen
- **WHEN** the shop of a seller with a published, a waiting, a draft and a banned listing is closed and reopened
- **THEN** after the closing only the published one is `held` with the reason `shop_not_active`, after the reopening it is `published` without a reason, and two events were written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestClosingHoldsOnlyWhatIsOnSale`

#### Scenario: Shop hold: Old and repeated events
- **WHEN** the closing arrives again, and an older active version arrives after it
- **THEN** no listing changes and no event is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestAnOldShopEventReleasesNothing`

#### Scenario: Shop hold: Many products
- **WHEN** a shop with 1,200 published listings is closed
- **THEN** all are held in one transaction with 1,200 events
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestAShopLargerThanABatchIsHeld`

#### Scenario: Shop hold: From the shop page to the search
- **WHEN** a seller closes the shop, buys a product of another shop, and reopens
- **THEN** the product leaves the search and cannot be put on sale, the order of the seller succeeds, and after the reopening the product is found again
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_rules.feature` `Shop rules: Close, buy and reopen`

### Requirement: Two reasons end one at a time

A held listing SHALL keep one prior status and SHALL return only when neither the account nor the shop blocks it. When one of two reasons ends, a listing whose prior status is `published` SHALL stay held and its reason SHALL be rewritten to the other one, with an event; a listing whose prior status is `pending_review` SHALL return to the queue when the account is released. When a held listing meets a second reason, the reason SHALL follow the rule "account first".

#### Scenario: Two reasons: Ban, close, lift the ban, reopen
- **WHEN** a seller with a published and a waiting listing is banned, closes the shop, is restored, and reopens
- **THEN** after the restore the first is not on sale: it is `held` with `shop_not_active` and the second is `pending_review`, and after the reopening the first is `published`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestTwoReasonsEndOneAtATime`

#### Scenario: Two reasons: Close, ban, reopen, lift the ban
- **WHEN** the shop is closed first and reopened while the seller is banned
- **THEN** the listing stays `held` with `seller_enforcement` until the ban is lifted and is then `published`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestReopeningDoesNotLiftABan`

### Requirement: Publishing in a shop that does not sell is refused

A create with the status `published` and an update from `draft` to `published` SHALL fail with `FAILED_PRECONDITION` and the reason `SHOP_NOT_SELLING` when the seller may not sell, before the content is screened and again in the transaction; a draft SHALL stay as it was. A seller with no shop at all SHALL get `SHOP_REQUIRED` instead. A create as a draft SHALL be allowed in a closed or suspended shop. An approval by staff SHALL store `held` with the prior status `published` and the reason that blocks; the audit entry SHALL name the status that was stored, or the decision `approve` when the state changes between the entry and the write.

#### Scenario: Not selling: Drafts stay drafts
- **WHEN** the owner of a closed shop publishes a draft, creates a published listing and creates a draft
- **THEN** the first two fail with `SHOP_NOT_SELLING`, nothing was screened, the draft is unchanged, and the third succeeds
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/selling_rule_test.go` `TestAClosedShopPublishesNothing`

#### Scenario: Not selling: Approval
- **WHEN** staff approve a waiting listing of a closed shop and the shop reopens
- **THEN** the listing is `held` first and `published` after the reopening, without a second decision
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestAnApprovalInAClosedShopWaits`

### Requirement: The owner still works on a listing that only the shop holds

A listing held with the reason `shop_not_active` SHALL accept an update, a delete and a change of price or stock by its owner. An update SHALL be screened as for a published listing when the content changes: a clean one stays `held`, one that needs review becomes `pending_review` without a prior status, and a request for `draft` makes it a draft without a prior status. A listing held for the account and a banned one SHALL stay locked, and a delete by the owner SHALL be refused also when the ban is applied after the listing was read.

#### Scenario: Held by the shop: Edited while closed
- **WHEN** the owner of a closed shop changes the price, the stock and then the title with a clean and with a forbidden word
- **THEN** the first three are stored and the listing stays `held`, the last one makes it `pending_review`, and reopening publishes no listing that waits for review
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/selling_rule_test.go` `TestAListingHeldByTheShopCanBeEdited`

#### Scenario: Held by the shop: Locked for a ban
- **WHEN** the seller is banned and the shop is closed, and the owner edits, deletes and changes the stock
- **THEN** each call is refused as for a ban today
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/selling_rule_test.go` `TestABanStillLocksAHeldListing`

#### Scenario: Held by the shop: Delete races a ban
- **WHEN** the owner deletes a listing held by the shop while a ban is applied to the seller
- **THEN** the delete fails with `FAILED_PRECONDITION` and the listing stays `held`
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/selling_rule_test.go` `TestADeleteThatRacesABanIsRefused`

### Requirement: Staff can take down a held listing

`ModerateListing` SHALL allow reject and ban for a `held` listing, with any reason of the hold, and SHALL clear its prior status. An approval of a held listing SHALL be refused.

#### Scenario: Held and moderated: It never returns
- **WHEN** staff ban one held listing of a closed shop and reject another, and the shop reopens
- **THEN** the first is `banned` and the second `rejected`, before and after the reopening, and each decision has its audit entry
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/selling_rule_pg_test.go` `TestABannedListingStaysBannedAfterReopening`

### Requirement: The seller is told why, but not once per product

`ModerationReason` SHALL have the value `SHOP_NOT_ACTIVE`, which only the server sets; a decision of staff and a report of a user with it SHALL be `INVALID_ARGUMENT`. `notification` SHALL have a label for it and SHALL create no notice for a listing held or released for it.

#### Scenario: Reason of a hold: Reserved
- **WHEN** staff reject a listing with the reason `SHOP_NOT_ACTIVE`
- **THEN** the call is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestTheShopReasonIsReservedForTheServer`

#### Scenario: Reason of a hold: No flood of notices
- **WHEN** a listing that staff approved earlier is held and released with its shop
- **THEN** `notification` stores no new notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_shop_test.go` `TestAClosedShopSendsNoListingNotice`

### Requirement: Ads of a shop that is not active take no slot

`promotion` SHALL read `shop.events` from the start of the topic in the group `promotion.shop` with the dead letters `shop.events.promotion.dlq` and SHALL store owner, shop, status and version, ignoring a version that is not newer and an erased user. An ad SHALL be served only when no stored shop of its seller is closed or suspended. `ShopErased` and the erasure of the user SHALL delete the row. The campaign itself SHALL not change and SHALL be served again after the reopening.

#### Scenario: Ads and shop: The next bidder gets the slot
- **WHEN** the shop of the highest bidder is closed and reopened
- **THEN** the second bidder gets the slot in between, and the highest one after it, with the budget unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/shop_status_pg_test.go` `TestAdsOfAClosedShopTakeNoSlot`

#### Scenario: Ads and shop: Order and erasure
- **WHEN** versions 1, 3 and 2 arrive, then `ShopErased`, then version 3 again after `UserErased`
- **THEN** version 3 is stored, then nothing, and nothing afterwards
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/shop_status_pg_test.go` `TestTheNewestShopStatusWins`

#### Scenario: Ads and shop: From the start of the topic
- **WHEN** a shop was closed before `promotion` started for the first time, and one record cannot be read
- **THEN** the status is stored and the record is in `shop.events.promotion.dlq`
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/shop_status_kafka_test.go` `TestShopEventsAreReadFromTheStart`
