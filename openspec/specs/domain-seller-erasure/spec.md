# domain-seller-erasure Specification

## Purpose
Deletes the listings and shop data of an erased seller from `listing`.

## Requirements

### Requirement: An erased seller's listings are deleted

WHEN `listing` consumes `platform.identity.v1.UserErased` from `identity.events`, THE SYSTEM SHALL, in one transaction, delete every listing whose `seller_id` equals the event `user_id` in any status together with its variants, and write one `ListingChanged` outbox row with `change_type` DELETED per deleted listing, attributed to principal `service-listing`. THE SYSTEM SHALL NOT keep the listings as archived, held or banned.

#### Scenario: Erased seller's listings in every status are deleted
- **WHEN** a seller owning 2 `published`, 1 `pending_review`, 1 `draft`, 1 `held` and 1 `banned` listing (one with 2 variants) is the subject of `UserErased`
- **THEN** 0 listings and 0 variants remain for that seller and exactly 6 `ListingChanged(DELETED)` outbox rows exist, one per deleted listing id
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsDeletesEveryStatus`

#### Scenario: Deleted listings leave the store
- **WHEN** the erasure of a seller with a published listing has been applied
- **THEN** within 60 s a search for the listing title returns 0 results and `GetListing` for its id returns `NotFound`
- **VERIFIED BY**: `e2e/tests/e2e/features/domain/seller_erasure.feature` `A deleted seller's listing leaves search and the catalogue`

#### Scenario: Delete events match the existing delete path
- **WHEN** a listing is deleted by the erasure
- **THEN** its `ListingChanged` envelope has `change_type` DELETED, carries the listing id and its pre-delete snapshot, and principal `service-listing`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsDeleteEventsMatchDeletePath`

#### Scenario: Other sellers' listings are not touched
- **WHEN** seller A is erased while seller B owns published listings
- **THEN** seller B's listings keep status `published` and no outbox row is written for them
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsOnlyTargetsUser`

#### Scenario: Erasure has no RPC entry point and owner checks stay
- **WHEN** seller B calls `DeleteListing` on a listing owned by seller A, or an anonymous caller calls any `listing` RPC naming seller A
- **THEN** the call is denied (`PermissionDenied` or `Unauthenticated`) and seller A's listing still exists
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestNoErasureRPCIsExposed`

#### Scenario: Roles in the event do not widen the delete
- **WHEN** `UserErased` carries `roles` empty or without `seller` for a user who owns 1 listing
- **THEN** that listing is deleted, and when the user owns none the handler succeeds and writes 0 rows
- **VERIFIED BY**: `contexts/catalog/listing/internal/events/erasure_test.go` `TestErasureRolesDoNotGateOrWidenDelete`

#### Scenario: Batch boundary of 500 listings
- **WHEN** a seller owning 501 listings is erased
- **THEN** all 501 listings are deleted and 501 outbox rows exist, from one committed transaction
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsBatchBoundary501`

### Requirement: Erasure is idempotent and atomic

THE SYSTEM SHALL record the event id in `processed_events` in the erasure transaction and SHALL treat a redelivered event, or a second `UserErased` for the same user, as a no-op that deletes 0 rows and writes 0 outbox rows. IF any step of the transaction fails, THEN THE SYSTEM SHALL roll back every change and return the error so the record is retried.

#### Scenario: Redelivered event is a no-op
- **WHEN** the same `UserErased` event id is consumed twice
- **THEN** the second delivery succeeds, deletes 0 rows and adds 0 outbox rows
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsRedeliveredEventIsNoop`

#### Scenario: Second event for the same user is a no-op
- **WHEN** a `UserErased` with a different event id for an already erased user is consumed
- **THEN** the handler succeeds and writes 0 outbox rows
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsSecondEventSameUserIsNoop`

#### Scenario: Store failure rolls back and retries
- **WHEN** the outbox write fails after 3 of 6 listings were deleted in the transaction
- **THEN** all 6 listings still exist after the rollback, the handler returns an error that is not permanent, and the next delivery deletes all 6
- **VERIFIED BY**: `listing` `internal/store` `TestEraseSellerListingsOutboxFailureRollsBackAndRetries`

#### Scenario: Erasure of a user with no listings
- **WHEN** `UserErased` is consumed for a user who owns 0 listings
- **THEN** the handler succeeds, 0 outbox rows are written and the event id is recorded as processed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsNoListings`

### Requirement: The erasure consumer is isolated and fails safe

THE SYSTEM SHALL consume `UserErased` with consumer group `listing.erasure` and DLQ topic `identity.events.listing.dlq`, SHALL ignore envelopes of any other type, and SHALL route a malformed envelope, a payload that cannot be unmarshalled, an empty `user_id` or a missing `erased_at` to the DLQ as a permanent error without deleting anything. THE SYSTEM SHALL NOT log the raw user id or listing ids.

#### Scenario: Malformed event goes to the DLQ
- **WHEN** a record on `identity.events` has an undecodable envelope, an empty `user_id` or no `erased_at`
- **THEN** the handler returns a permanent error, the record appears on `identity.events.listing.dlq`, and 0 listings are deleted
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/erasure_wiring_test.go` `TestErasureMalformedEventGoesToTeamDomainDLQ`, `contexts/catalog/listing/internal/events/erasure_test.go` `TestErasureEmptyUserIDIsPermanent`

#### Scenario: Other event types are ignored
- **WHEN** a `UserStatusChanged(BANNED)` or `UserRegistered` envelope is read by the erasure consumer
- **THEN** it returns success without deleting any listing, and the existing hold consumer still holds the listings
- **VERIFIED BY**: `contexts/catalog/listing/internal/events/erasure_test.go` `TestErasureIgnoresOtherEventTypes`, `contexts/catalog/listing/internal/app/erasure_wiring_test.go` `TestErasurePoisonEventDoesNotBlockSellerHold`

#### Scenario: A poison erasure event does not block seller hold
- **WHEN** a malformed `UserErased` sits in the erasure group while a `UserStatusChanged(SUSPENDED)` arrives
- **THEN** the suspended seller's listings are held within 60 s because the groups are independent
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/erasure_wiring_test.go` `TestErasurePoisonEventDoesNotBlockSellerHold`

#### Scenario: Logs carry no raw identifiers
- **WHEN** an erasure of a seller is applied
- **THEN** the log lines of the consumer contain a hashed user key and counts, and contain neither the raw user id nor any listing id
- **VERIFIED BY**: `contexts/catalog/listing/internal/events/erasure_test.go` `TestErasureLogsNoRawIdentifiers`

### Requirement: An erased seller creates no new shop data

The erasure SHALL store the lowercase hex SHA-256 of the user id and the time in `erased_sellers`, in the erasure transaction, and SHALL NOT store or log the raw id for it. `CreateListing` and `CreateBundle` SHALL look for the mark of their caller in the transaction of the write, under a lock per seller that the erasure takes before its deletes. WHEN the caller is marked, THE SYSTEM SHALL store nothing and SHALL answer `PERMISSION_DENIED` with the message `account no longer exists`. THE SYSTEM SHALL delete a mark 14 days after it was written.

#### Scenario: A token that outlives the account creates nothing
- **WHEN** a seller is erased and then creates a listing or a bundle with a token that is still valid
- **THEN** each write is refused, 0 listings, bundles and outbox rows are added, and the same writes of another seller succeed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestAnErasedSellerStoresNoNewShopData`

#### Scenario: The refusal is a permission error
- **WHEN** `CreateListing` or `CreateBundle` is called by an erased seller
- **THEN** the call returns `PERMISSION_DENIED` with `account no longer exists` and no user id
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/erased_seller_test.go` `TestWritesOfAnErasedSellerArePermissionDenied`

#### Scenario: A write and the erasure of its seller overlap
- **WHEN** a listing and a bundle are written while the erasure of the same seller runs, in any order
- **THEN** each write is either removed by the erasure or refused, and 0 rows of the seller remain
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestWritesDuringTheErasureLeaveNoShopData`

#### Scenario: The mark holds no raw id and rolls back with the erasure
- **WHEN** the erasure of a seller fails after the mark was written, and is then delivered again
- **THEN** no mark exists after the failure, and after the second delivery one row holds the SHA-256 of the user id
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestTheMarkIsAHashAndRollsBackWithTheErasure`

#### Scenario: A mark is deleted after 14 days
- **WHEN** the sweeper runs with one mark of 15 days and one of 13 days
- **THEN** the mark of 15 days is gone and the one of 13 days stays
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestAMarkIsDeletedAfter14Days`

### Requirement: A status event stores no id of an erased seller

`UserStatusChanged` and `UserErased` arrive in separate consumer groups, in any order. The handling of a status event SHALL look for the mark of the seller under the lock per seller that the erasure takes. WHEN the seller is marked, THE SYSTEM SHALL record the event as processed, SHALL change no listing and SHALL store no row in `seller_status_applied`.

#### Scenario: A status event after the erasure stores no user id
- **WHEN** a suspension and then a reinstatement of an erased seller are delivered after the erasure
- **THEN** both events are recorded as processed and are not applied: `seller_status_applied` has 0 rows of the seller, and the status of another seller is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestAStatusEventAfterTheErasureStoresNoUserID`

#### Scenario: A status event and the erasure overlap
- **WHEN** a suspension is handled while the erasure of the same seller runs, in any order
- **THEN** `seller_status_applied` has 0 rows of the seller after both
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestAStatusEventDuringTheErasureLeavesNoUserID`

### Requirement: Erasure also removes the shop data that listing holds

WHEN the erasure of a seller is applied, THE SYSTEM SHALL in the same transaction delete every `bundles` row owned by the user, the user's copy of the shop with its featured products and the user's `seller_status_applied` row, and SHALL leave other sellers' shop copies and bundles unchanged.

#### Scenario: Shop data and bundles are deleted
- **WHEN** an erased seller has a shop copy, featured products, 2 bundles and a status row and is erased
- **THEN** none of them is left
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsDeletesStorefrontBundlesAndStatusRow`

#### Scenario: Failed shop-data delete rolls back the listings too
- **WHEN** deleting the bundles fails after the listings were deleted in the transaction
- **THEN** the transaction is rolled back, all listings and the shop copy still exist, and the handler returns an error that is not permanent
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsShopDataFailureRollsBackListings`

#### Scenario: Another seller's shop data and bundles survive
- **WHEN** seller A is erased while seller B has a shop copy and 3 bundles
- **THEN** seller B's shop copy and 3 bundles are unchanged
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` `TestEraseSellerListingsOtherSellersShopDataSurvives`
