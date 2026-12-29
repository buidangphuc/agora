## ADDED Requirements

### Requirement: listing copies each shop from shop.events

`listing` SHALL read `shop.events` from the start of the topic in the group `listing.shop` with the dead letters `shop.events.listing.dlq`, and SHALL store shop id, owner id, status, province and version of each shop. `ShopChanged` SHALL be applied in one transaction under the lock of the seller: nothing for an erased seller, nothing when the stored version is newer; the copy is written when the version is newer than the stored one. Status, moderation reason and time of change of a listing SHALL stay as they are, and no `ListingChanged` SHALL be sent. `ShopErased` SHALL delete the copy and the featured products. The erasure of a seller SHALL delete both too.

#### Scenario: Shop copy: Applied once and in order
- **WHEN** versions 1, 3, 2 and 3 again arrive for one shop
- **THEN** the copy holds version 3 and its values
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestAnOlderVersionChangesNothing`

#### Scenario: Shop copy: An erased seller
- **WHEN** `UserErased` was applied and a `ShopChanged` of the seller arrives, and in the other order
- **THEN** no copy and no featured product of the seller is left either way, and the event is not repeated
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestAnErasedSellerHasNoCopy`

#### Scenario: Shop copy: From the start of the topic
- **WHEN** a shop was announced before `listing` started for the first time, and one record cannot be read
- **THEN** the shop is in the copy, and the record is in `shop.events.listing.dlq`
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/shop_consumer_test.go` `TestShopEventsAreReadFromTheStart`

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

## MODIFIED Requirements

### Requirement: Featured products belong to a shop

`SetFeaturedListings` SHALL replace the featured products of a shop in the given order. It SHALL need `listing.write` and the owner of the shop; each product SHALL belong to the caller, none twice; the number SHALL follow the `featured_listings` entitlement of the owner, with reason `PLAN_FEATURED_LIMIT`; an empty list SHALL always be allowed. A shop unknown to the copy SHALL be looked up as at a creation; `NOT_FOUND` when there is none and `UNAVAILABLE` when `shop` does not answer. `ListFeaturedListings` SHALL need `listing.read`, also for visitors, and return the ids in order: all for the owner, only published ones for everybody else. A deleted listing SHALL leave the list.

#### Scenario: Featured: Set and read
- **WHEN** the owner sets three products, one of them a draft, then sets two in another order
- **THEN** the owner reads what was set each time, and a visitor reads the published ones in that order
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/featured_test.go` `TestFeaturedProductsAreSetAndRead`

#### Scenario: Featured: Refused
- **WHEN** another seller, a product of somebody else, the same product twice, more than the plan allows and an unknown shop are sent
- **THEN** the calls fail with `PERMISSION_DENIED`, `INVALID_ARGUMENT` twice, `RESOURCE_EXHAUSTED` with the reason and `NOT_FOUND`, and the list is unchanged
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/featured_test.go` `TestFeaturedProductsAreRefused`

#### Scenario: Featured: A deleted product
- **WHEN** a featured listing is deleted
- **THEN** it is gone from the list and the others keep their order
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_pg_test.go` `TestADeletedProductLeavesTheList`

## REMOVED Requirements

### Requirement: A command opens the shops of today

**Reason**: Every seller with products has a shop, and `shop_id` is `NOT NULL`.
**Migration**: A seller opens a shop with `ShopService.CreateShop`.

### Requirement: listing keeps a copy of each shop

**Reason**: The requirement is restated without the removed RPCs.
**Migration**: Replaced by "listing copies each shop from shop.events".
