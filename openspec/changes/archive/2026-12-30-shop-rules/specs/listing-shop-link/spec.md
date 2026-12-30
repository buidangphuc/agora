## ADDED Requirements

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

## REMOVED Requirements

### Requirement: A new product names its shop

**Reason**: a product without a shop is refused now, no longer stored for a later event.
**Migration**: requirement "A new product needs a shop".
