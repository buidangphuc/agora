## ADDED Requirements

### Requirement: Screens read shop names in one batch

Screens SHALL read shop names with `ShopService.BatchGetShops` by owner id, at most 100 ids per call. The gateway SHALL only forward the call (no composition, no business logic).

#### Scenario: A cart with two sellers returns both names in one batch
- **WHEN** a buyer's cart holds items from sellers A ("Shop Alpha") and B ("Shop Beta") and the cart page loads
- **THEN** exactly one `BatchGetShops` call is made with both owner ids, and each cart group header shows its own name
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/cart.test.ts` `two sellers -> exactly one batch call and each item gets its name`, `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`

#### Scenario: Following list resolves names in one batch
- **WHEN** a buyer follows three sellers and opens `/account/following`
- **THEN** one `ListFollowedSellers` call and one `BatchGetShops` call are made, and each row shows the name of the shop
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/follow.test.ts` `listFollowedSellers resolves names with one batch call`

#### Scenario: A failed batch lookup keeps the cart
- **WHEN** `BatchGetShops` fails while the cart loads
- **THEN** every item is still returned, without a shop name
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/cart.test.ts` `batch failure -> items still returned with empty names`

## REMOVED Requirements

### Requirement: Storefront carries a seller-owned display name

**Reason**: The name of a shop belongs to `shop`; `listing` has no storefront.
**Migration**: `ShopService.CreateShop` and `UpdateShop` set the name, and `GetShop` returns it.

### Requirement: Batch lookup of shop display names

**Reason**: The requirement is restated without the removed RPCs.
**Migration**: Replaced by "Screens read shop names in one batch".
