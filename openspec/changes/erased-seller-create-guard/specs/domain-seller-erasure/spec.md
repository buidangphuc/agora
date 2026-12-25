## ADDED Requirements

### Requirement: An erased seller creates no new shop data

The erasure SHALL store the lowercase hex SHA-256 of the user id and the time in `erased_sellers`, in the erasure transaction, and SHALL NOT store or log the raw id for it. `CreateListing`, `CreateBundle` and `UpsertStorefront` SHALL look for the mark of their caller in the transaction of the write, under a lock per seller that the erasure takes before its deletes. WHEN the caller is marked, THE SYSTEM SHALL store nothing and SHALL answer `PERMISSION_DENIED` with the message `account no longer exists`. THE SYSTEM SHALL delete a mark 14 days after it was written.

#### Scenario: A token that outlives the account creates nothing
- **WHEN** a seller is erased and then creates a listing, creates a bundle or saves a shop page with a token that is still valid
- **THEN** each write is refused, 0 listings, bundles, storefronts and outbox rows are added, and the same writes of another seller succeed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/erased_seller_pg_test.go` `TestAnErasedSellerStoresNoNewShopData`, `e2e/tests/e2e/features/domain/seller_erasure.feature` `Erased seller's listings in every status are deleted`

#### Scenario: The refusal is a permission error
- **WHEN** `CreateListing`, `CreateBundle` or `UpsertStorefront` is called by an erased seller
- **THEN** the call returns `PERMISSION_DENIED` with `account no longer exists` and no user id
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/erased_seller_test.go` `TestWritesOfAnErasedSellerArePermissionDenied`

#### Scenario: A write and the erasure of its seller overlap
- **WHEN** a listing, a bundle and a shop page are written while the erasure of the same seller runs, in any order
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
