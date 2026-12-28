## ADDED Requirements

### Requirement: listing keeps a copy of each shop

`listing` SHALL read `shop.events` from the start of the topic in the group `listing.shop` with the dead letters `shop.events.listing.dlq`, and SHALL store shop id, owner id, status, province and version of each shop. `ShopChanged` SHALL be applied in one transaction under the lock of the seller: nothing for an erased seller, nothing when the stored version is newer; the copy is written when the version is newer than the stored one, and every listing and bundle of the owner without a shop gets the shop id, also when the same version arrives again. Status, moderation reason and time of change of a listing SHALL stay as they are, and no `ListingChanged` SHALL be sent. `ShopErased` SHALL delete the copy and the featured products. The erasure of a seller SHALL delete both too.

#### Scenario: Shop copy: Applied once and in order
- **WHEN** versions 1, 3, 2 and 3 again arrive for one shop
- **THEN** the copy holds version 3 and its values
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestAnOlderVersionChangesNothing`

#### Scenario: Shop copy: Present products get their shop
- **WHEN** the first event of a shop arrives for a seller with a published, a draft and a held listing and a bundle
- **THEN** all four have the shop id, the held one is still held with its reason, and no outbox row is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestTheFirstEventLinksPresentProducts`

#### Scenario: Shop copy: An erased seller
- **WHEN** `UserErased` was applied and a `ShopChanged` of the seller arrives, and in the other order
- **THEN** no copy and no featured product of the seller is left either way, and the event is not repeated
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestAnErasedSellerHasNoCopy`

#### Scenario: Shop copy: From the start of the topic
- **WHEN** a shop was announced before `listing` started for the first time, and one record cannot be read
- **THEN** the shop is in the copy, and the record is in `shop.events.listing.dlq`
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/shop_consumer_test.go` `TestShopEventsAreReadFromTheStart`

### Requirement: A new product names its shop

Every way to create a listing or a bundle SHALL write the shop id of the copy inside the transaction, under the lock of the seller. IF the copy has no shop of the seller, THEN `listing` SHALL ask `GetShop` once, before the transaction, for 2 seconds at most, and SHALL pass the answer through the same function as an event. IF there is no shop or no answer, THEN the product SHALL be created without a shop id and a later event SHALL add it.

#### Scenario: Product and shop: Known shop
- **WHEN** a listing and a bundle are created while `shop` is down and the copy has the shop
- **THEN** both have the shop id and `shop` was not called
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAKnownShopNeedsNoCall`

#### Scenario: Product and shop: The event has not arrived yet
- **WHEN** the first listing is created right after the shop, before its event
- **THEN** the listing has the shop id, and the event changes nothing later
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAnUnknownShopIsLookedUpOnce`

#### Scenario: Product and shop: Nothing is refused
- **WHEN** the seller has no shop, and when `shop` does not answer
- **THEN** the listing is created without a shop id within 3 seconds, and gets it with the first event
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/shop_link_test.go` `TestAProductWithoutAShopIsStillCreated`

#### Scenario: Product and shop: Event and creation at once
- **WHEN** the first event of a shop and 20 creations run at the same moment
- **THEN** no product is left without the shop id
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/shop_copy_pg_test.go` `TestCreationAndFirstEventLeaveNoGap`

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

`SetFeaturedListings` SHALL replace the featured products of a shop in the given order. It SHALL need `listing.write` and the owner of the shop; each product SHALL belong to the caller, none twice; the number SHALL follow the plan as for the storefront, with reason `PLAN_FEATURED_LIMIT`; an empty list SHALL always be allowed. A shop unknown to the copy SHALL be looked up as at a creation; `NOT_FOUND` when there is none and `UNAVAILABLE` when `shop` does not answer. `ListFeaturedListings` SHALL need `listing.read`, also for visitors, and return the ids in order: all for the owner, only published ones for everybody else. A deleted listing SHALL leave the list.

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

### Requirement: A command opens the shops of today

`listing open-shops` SHALL take every seller id found on a listing, a bundle or a storefront and not erased, call `ImportShop` with name, slug, tagline and theme of the storefront and a fixed ward of Hà Nội, and pass the answer through the same function as an event. A seller without a valid name SHALL get "Shop #" with the first six characters of the id. The featured products of the storefront that still exist and belong to the seller SHALL be copied once per shop; after a `SetFeaturedListings` they SHALL never be copied. A failure SHALL not stop the others. The command SHALL print the numbers of sellers, opened, present and failed, and of listings and bundles without a shop, SHALL log no id in clear, and SHALL end with an error unless failed and both rests are 0.

#### Scenario: Open shops: Everybody gets one
- **WHEN** the command runs for a seller with a storefront, one with listings only, one with a bundle, one with an empty name and an erased one
- **THEN** four shops are imported, nothing is left without a shop, and the command ends well
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/open_shops_test.go` `TestEverySellerOfTodayGetsAShop`

#### Scenario: Open shops: A second run
- **WHEN** the owner took a featured product away after the first run and the command runs again
- **THEN** no row changes and the product stays away
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/open_shops_test.go` `TestASecondRunChangesNothing`

#### Scenario: Open shops: One failure
- **WHEN** the import of one of three sellers fails, and then the command runs again without the failure
- **THEN** the first run serves two and ends with an error, the second serves the third and ends well
- **VERIFIED BY**: `contexts/catalog/listing/internal/app/open_shops_test.go` `TestOneFailureDoesNotStopTheOthers`
