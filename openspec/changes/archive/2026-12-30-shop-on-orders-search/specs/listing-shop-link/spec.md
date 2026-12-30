## ADDED Requirements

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
