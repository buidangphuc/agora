## ADDED Requirements

### Requirement: The table of the old storefront is gone

Migration `0004` of `listing` SHALL drop the table `storefronts` and SHALL change no row of another table. The release before SHALL run on the new schema. The column `shops_copy.featured_set` SHALL stay for the release before and SHALL be written by nobody else.

#### Scenario: Old table: Dropped without touching products
- **WHEN** a database at `0003` holds listings, bundles, shop copies, featured products and one storefront, and migration `0004` runs, then down, then up
- **THEN** the table is gone, back and empty, and gone, and the rows of the other tables are the same each time
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/storefronts_dropped_pg_test.go` `TestTheStorefrontTableIsDropped`

#### Scenario: Old table: The release before still runs
- **WHEN** the schema is at `0004` and the statements of the release before write a listing, a bundle, a shop copy and the mark `featured_set`
- **THEN** they succeed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestTheReleaseBeforeRunsOnTheNewSchema`

#### Scenario: Old table: Featured products without the mark
- **WHEN** the owner sets the featured products of a shop, and a stranger and an unknown shop are sent
- **THEN** the list is stored and `featured_set` keeps its value, and the others get `NOT_FOUND` and change nothing
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_pg_test.go` `TestSetFeaturedNeedsTheOwnShop`

#### Scenario: Old table: Two changes at once
- **WHEN** two changes of the featured products of one shop run in parallel
- **THEN** the stored list is one of the two, complete and in order
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_pg_test.go` `TestParallelSetFeaturedKeepsOneList`

### Requirement: Deleted RPCs of listing and shop are breaking again

`contracts/buf.yaml` SHALL NOT except `platform/shop/v1/shop.proto` from any breaking rule, and SHALL NOT except `platform/listing/v1/listing.proto` from `RPC_NO_DELETE`.

#### Scenario: Breaking rules: The exceptions are closed
- **WHEN** the breaking configuration is read
- **THEN** neither exception is in it, so the check fails on a deleted RPC of these files
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestTheBreakingExceptionsAreClosed`

## MODIFIED Requirements

### Requirement: Every product row names its shop

The columns `listings.shop_id` and `bundles.shop_id` SHALL be `NOT NULL`. The migration SHALL fail and change nothing while a row lacks a shop. A write for a seller whose shop copy is missing SHALL be refused with `SHOP_REQUIRED` and SHALL NOT surface as an internal error. No code of `listing` outside the migrations SHALL read or write the table `storefronts`.

#### Scenario: Product without a shop: The migration refuses it
- **WHEN** migration `0003` runs on a database in which one listing or one bundle has no `shop_id`, and again after the row got one
- **THEN** the first run fails and both columns stay nullable, and the second run makes both `NOT NULL`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestMigrationRefusesAProductWithoutAShop`

#### Scenario: Product without a shop: A write without a shop copy
- **WHEN** a listing and a bundle are created for a seller without a row in `shops_copy`
- **THEN** both are refused with `SHOP_REQUIRED` and no row is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestAProductWithoutAShopIsRefused`

#### Scenario: Product without a shop: The release before still runs
- **WHEN** the schema is at `0004` and the statements of the release before write a listing and a bundle
- **THEN** they succeed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestTheReleaseBeforeRunsOnTheNewSchema`

#### Scenario: Product without a shop: Nobody names the old table
- **WHEN** the Go files of `listing` are searched
- **THEN** none names the table `storefronts`, except this test and the test of migration `0004`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestNoCodeUsesTheStorefrontTable`

#### Scenario: Product without a shop: The erasure
- **WHEN** a seller with listings, bundles, featured products and a shop copy is erased
- **THEN** all of them are gone
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` (the present erasure test, without the storefront)
