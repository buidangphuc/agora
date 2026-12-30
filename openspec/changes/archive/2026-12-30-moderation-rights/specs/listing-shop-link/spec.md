## ADDED Requirements

### Requirement: The mark of the old import is gone

Migration `0005` of `listing` SHALL drop the column `shops_copy.featured_set` and SHALL change nothing else. The release before SHALL run on the new schema, because it does not write the column.

#### Scenario: Old mark: Dropped
- **WHEN** a database at `0004` holds shop copies and featured products and migration `0005` runs
- **THEN** the column is gone, no row is missing or changed, and featured products are set and read as before
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_mark_dropped_pg_test.go` `TestTheFeaturedMarkIsDropped`

### Requirement: Deleted RPCs of listing and shop are breaking again

`contracts/buf.yaml` SHALL NOT except `platform/shop/v1/shop.proto` from any breaking rule, and SHALL NOT except `platform/listing/v1/listing.proto` from `RPC_NO_DELETE`.

#### Scenario: Breaking rules: The exceptions are closed
- **WHEN** the breaking configuration is read
- **THEN** neither exception is in it, so the check fails on a deleted RPC of these files
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestTheBreakingExceptionsAreClosed`

## MODIFIED Requirements

### Requirement: The table of the old storefront is gone

Migration `0004` of `listing` SHALL drop the table `storefronts` and SHALL change no row of another table. The release before SHALL run on the newest schema.

#### Scenario: Old table: Dropped without touching products
- **WHEN** a database at `0003` holds listings, bundles, shop copies, featured products and one storefront, and migration `0004` runs, then down, then up
- **THEN** the table is gone, back and empty, and gone, and the rows of the other tables are the same each time
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/storefronts_dropped_pg_test.go` `TestTheStorefrontTableIsDropped`

#### Scenario: Old table: The release before still runs
- **WHEN** the schema is at `0005` and the statements of the release before write a listing, a bundle and a shop copy and lock the shop row
- **THEN** they succeed
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestTheReleaseBeforeRunsOnTheNewSchema`

#### Scenario: Old table: Featured products without the mark
- **WHEN** the owner sets the featured products of a shop, and a stranger and an unknown shop are sent
- **THEN** the list is stored, and the others get `NOT_FOUND` and change nothing
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_pg_test.go` `TestSetFeaturedNeedsTheOwnShop`

#### Scenario: Old table: Two changes at once
- **WHEN** two changes of the featured products of one shop run in parallel
- **THEN** the stored list is one of the two, complete and in order
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_pg_test.go` `TestParallelSetFeaturedKeepsOneList`
