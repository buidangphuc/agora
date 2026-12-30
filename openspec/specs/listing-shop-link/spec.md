# listing-shop-link Specification

## Purpose
How `listing` knows the shop of each product: its copy of the shops, the shop id on every listing and bundle, and the featured products of a shop.

## Requirements

### Requirement: listing remembers that an account is held

`listing` SHALL store with the last status event of a seller whether the account is held: true for `SUSPENDED` and `BANNED`, false for `ACTIVE` and `RESTRICTED`. The migration SHALL set it for each seller with a listing that is held for `seller_enforcement`. A version of `listing` from before the migration SHALL run on the new schema.

#### Scenario: Held account: Stored
- **WHEN** a seller is banned, then restored, and an older event follows
- **THEN** the mark is true, then false, and stays false
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/seller_hold_pg_test.go` `TestTheHeldMarkFollowsTheAccount`

#### Scenario: Held account: The migration
- **WHEN** the migration runs on a database with a held seller, an active one, and a listing rejected by staff
- **THEN** only the held seller is marked, no listing changes, and an insert with the columns of today works
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/migrations_pg_test.go` `TestTheShopMigrationMarksHeldSellers`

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

### Requirement: A new product needs a shop

Every way to create a listing or a bundle SHALL write the shop id of the copy inside the transaction, under the lock of the seller. IF the copy has no shop of the seller, THEN `listing` SHALL ask `GetShop` once, before the transaction, for 2 seconds at most, and SHALL pass the answer through the same function as an event. IF there is no shop, THEN the call SHALL fail with `FAILED_PRECONDITION` and the reason `SHOP_REQUIRED`; IF `shop` does not answer, THEN with `UNAVAILABLE`. Nothing SHALL be stored in both cases.

#### Scenario: Product and shop: Known shop
- **WHEN** a listing and a bundle are created while `shop` is down and the copy has the shop
- **THEN** both have the shop id and `shop` was not called
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAKnownShopNeedsNoCall`

#### Scenario: Product and shop: The event has not arrived yet
- **WHEN** the first listing is created right after the shop, before its event
- **THEN** the listing has the shop id, and the event changes nothing later
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAnUnknownShopIsLookedUpOnce`

#### Scenario: Product and shop: No shop, no product
- **WHEN** a seller without a shop creates a listing and a bundle, and another one does so while `shop` does not answer
- **THEN** the first gets `SHOP_REQUIRED` twice, the second `UNAVAILABLE` twice within 3 seconds, and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAProductWithoutAShopIsRefused`

#### Scenario: Product and shop: Event and creation at once
- **WHEN** the first event of a shop and 20 creations run at the same moment
- **THEN** no stored product is without the shop id
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestCreationAndFirstEventLeaveNoGap`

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

### Requirement: A listing names its shop to its readers

`listing` SHALL set `Listing.shop_id` from the stored listing in every response that returns a `Listing` and in every `ListingChanged` it publishes. A `shop_id` sent by a client SHALL change nothing.

#### Scenario: Listing shop: Every read names the shop
- **WHEN** a seller with a shop creates a listing and it is read by id, in a batch and in a list
- **THEN** every answer carries the id of the shop
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_shop_pg_test.go` `TestEveryReadOfAListingNamesItsShop`

#### Scenario: Listing shop: A sent shop is ignored
- **WHEN** a seller creates and updates a listing with the shop id of somebody else
- **THEN** the sent id is not stored and the listing keeps the shop of the seller
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_shop_pg_test.go` `TestASentShopIsIgnored`

#### Scenario: Listing shop: Every change event names the shop
- **WHEN** a listing is created, updated, moderated, held, restored, changed by an offer update or erased
- **THEN** every `ListingChanged` carries the id of the shop
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_shop_pg_test.go` `TestEveryListingChangedNamesTheShop`
