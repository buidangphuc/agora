# shop-display-name Specification

## Purpose
Defines how screens read the name of a shop, falling back to "Shop #" when the name is missing or the lookup fails.

## Requirements

### Requirement: The UI renders a deterministic shop label

`buyer` and `seller` SHALL build every shop label through a single `shopLabel(sellerId, name)` helper: the
trimmed name of the shop from `shop` when non-empty, otherwise `Shop #<first 6 characters of sellerId>`. A failed or empty
name lookup SHALL NOT fail the page. The cart (`ViewCartItem.sellerDisplayName`), the checkout, the chat, the orders, the search filter, the PDP shop header,
`/shop/<id>`, `/account/following` and the seller pages SHALL use it.

#### Scenario: Fallback when the seller has no name

- **WHEN** the cart contains an item whose `sellerId` is "abc123xyz" and no name is available for it
- **THEN** the group header reads "Shop #abc123"
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartGroups.test.tsx` `falls back to Shop #<6 chars> only for an empty name`

#### Scenario: Lookup failure does not break the page

- **WHEN** `BatchGetShops` fails or returns `Unimplemented` while the cart loads
- **THEN** the cart still renders every item and every group header uses the "Shop #<6 chars>" fallback
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/cart.test.ts` `batch failure -> items still returned with empty names`, `apps/buyer/src/features/cart/CartGroups.test.tsx` `falls back to Shop #<6 chars> only for an empty name`

#### Scenario: Product detail shop header shows the name

- **WHEN** a buyer opens a listing whose seller has a shop named "Tiem Hoa Nho"
- **THEN** the shop header shows "Tiem Hoa Nho" and links to `/shop/<shop id>`
- **VERIFIED BY**: `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `shows the real shop name, the rating summary and a link to the storefront`, `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders the shop name from the shop-display-name contract in the shop card`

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
