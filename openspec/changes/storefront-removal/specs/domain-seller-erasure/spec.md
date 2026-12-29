## ADDED Requirements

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

## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Erasure also removes the seller's shop data

**Reason**: The requirement is restated without the removed RPCs.
**Migration**: Replaced by "Erasure also removes the shop data that listing holds".
