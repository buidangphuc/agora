## MODIFIED Requirements

### Requirement: Storefront carries a seller-owned display name

`listing.v1.Storefront` SHALL expose `display_name` (field 7). In `listing` only the
owning seller can set it through `UpsertStorefront` (seller id forced from the authenticated principal), it
SHALL be trimmed and, when non-empty, 1 to 80 characters with no control characters, and `GetStorefront`
SHALL return it. An empty value means "unset". The name that buyers, sellers and notices see SHALL come from the service `shop`; `listing open-shops` SHALL read this field to open the shop of a seller. The contract change SHALL be additive, and `buf lint` and
`buf breaking` SHALL pass.

#### Scenario: The name is returned for a storefront

- **WHEN** seller S upserts a storefront with `display_name` "  Tiem Hoa Nho  " and a visitor calls
  `GetStorefront` for S
- **THEN** the response storefront has `display_name` equal to "Tiem Hoa Nho"
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestDisplayNameValidation`

#### Scenario: A name change is reflected

- **WHEN** seller S upserts a storefront with `display_name` "Tiem Hoa Nho" and later upserts it again with
  "Tiem Hoa Lon"
- **THEN** the next `GetStorefront` and `BatchGetStorefronts` for S return "Tiem Hoa Lon"
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/storefront_pg_test.go` `TestPostgresStorefrontUpsertReplacesDisplayName`, `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestDisplayNameValidation`

#### Scenario: Invalid names are rejected

- **WHEN** a seller upserts a storefront with a `display_name` longer than 80 characters or containing a
  control character
- **THEN** the call fails with `InvalidArgument` and the stored name is unchanged
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestDisplayNameValidation`

#### Scenario: A seller cannot set another seller's name

- **WHEN** seller A sends an `UpsertStorefront` whose body names `seller_id` of seller B with a
  `display_name`
- **THEN** the name is stored on A's own storefront and B's name is unchanged
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestUpsertStorefrontIgnoresBodySellerID`, `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestDisplayNameValidation`

### Requirement: Batch lookup of shop display names

`ListingService.BatchGetStorefronts` SHALL accept up to 100 `seller_ids` and return one `ShopSummary`
(`seller_id`, `display_name`, `slug`) per seller that has a storefront, using a single store query. Unknown
sellers SHALL be omitted, duplicates ignored, and more than 100 ids SHALL fail with `InvalidArgument`. The
gateway SHALL only forward the call (no composition, no business logic). Screens SHALL read shop names with `ShopService.BatchGetShops` by owner id, at most 100 ids per call, not with this RPC.

#### Scenario: A cart with two sellers returns both names in one batch
- **WHEN** a buyer's cart holds items from sellers A ("Shop Alpha") and B ("Shop Beta") and the cart page loads
- **THEN** exactly one `BatchGetShops` call is made with both owner ids, and each cart group header shows its own name
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/cart.test.ts` `two sellers -> exactly one batch call and each item gets its name`, `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`

#### Scenario: An unknown or deleted seller gives an empty name

- **WHEN** `BatchGetStorefronts` is called with seller ids A (has a name) and Z (no storefront row)
- **THEN** the response contains an entry for A only and the call succeeds
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestBatchGetStorefronts`

#### Scenario: Duplicates and oversize requests

- **WHEN** `BatchGetStorefronts` is called with the same seller id three times, or with 101 distinct ids
- **THEN** the first returns a single entry for that seller and the second fails with `InvalidArgument`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/storefront_test.go` `TestBatchGetStorefronts`

#### Scenario: Following list resolves names in one batch
- **WHEN** a buyer follows three sellers and opens `/account/following`
- **THEN** one `ListFollowedSellers` call and one `BatchGetShops` call are made, and each row shows the name of the shop
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/follow.test.ts` `listFollowedSellers resolves names with one batch call`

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
