## ADDED Requirements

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
- **WHEN** the schema is at `0003` and the statements of the release before write a listing, a bundle and a storefront
- **THEN** they succeed, because the table `storefronts` is still there
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestTheReleaseBeforeRunsOnTheNewSchema`

#### Scenario: Product without a shop: Nobody names the old table
- **WHEN** the Go files of `listing` are searched
- **THEN** none names the table `storefronts`, except this test and the test of the release before
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_not_null_pg_test.go` `TestNoCodeUsesTheStorefrontTable`

#### Scenario: Product without a shop: The erasure
- **WHEN** a seller with listings, bundles, featured products and a shop copy is erased
- **THEN** all of them are gone
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_erasure_test.go` (the present erasure test, without the storefront)
