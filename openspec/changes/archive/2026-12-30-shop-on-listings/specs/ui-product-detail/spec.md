## MODIFIED Requirements

### Requirement: ShopHeaderCard is shared by the PDP and the storefront

`ShopHeaderCard` SHALL render an `Avatar`, the name of the shop from `shop` (read by owner id; "Shop #" followed by the first 6 characters of the seller id only when the name is empty), a `Statistic` row with the shop rating from the shop
rating summary (keeping `data-testid="shop-rating-summary"`), and actions (`ChatWithSellerButton`, `Xem Shop` on
the PDP; `FollowSellerButton`, `ChatWithSellerButton` on the storefront). The PDP SHALL use `variant="compact"`;
`/shop/[id]` SHALL use `variant="hero"` with the banner and tagline of the shop when present. A link to the shop page SHALL use the shop id, and the owner id when there is no shop. The storefront price
sort tabs SHALL be driven by `?sort=price_asc|price_desc` (default: all). No fabricated rating, response-rate or
tenure value SHALL be rendered in either place.

#### Scenario: The shop card shows the real shop name

- **WHEN** the name of the seller's shop is "Cửa hàng Hoa Mai"
- **THEN** the PDP shop card and the storefront header show "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders the shop name from the shop-display-name contract in the shop card`; `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `renders the shop name as the h1, the banner and tagline, and real stats`; `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `draws the shop id and keys the seller data by its owner`; `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`

#### Scenario: An empty shop name falls back

- **WHEN** the seller has no shop or its name is empty
- **THEN** the shop card shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `falls back to Shop # plus 6 characters for an empty or missing name`

#### Scenario: The PDP shop card links to the storefront

- **WHEN** a buyer clicks `Xem Shop` in the PDP shop card
- **THEN** the browser navigates to `/shop/<shop id>` whose header is the same component in hero variant
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders the shop name from the shop-display-name contract in the shop card`; `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `renders the shop name as the h1, the banner and tagline, and real stats`

#### Scenario: Storefront sort is in the URL

- **WHEN** a buyer selects "Giá: Thấp đến Cao" on `/shop/<id>`
- **THEN** the URL contains `sort=price_asc` and the grid is ordered by ascending price; reloading keeps it
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `hands the ?sort= of the URL to the storefront view`

#### Scenario: A shop with no ratings shows an empty rating

- **WHEN** the seller has zero reviews
- **THEN** the shop card shows "Chưa có đánh giá" instead of "0.0 / 5.0"
- **VERIFIED BY**: `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `shows Chưa có đánh giá, not 0.0 / 5.0, for a shop with no reviews`
