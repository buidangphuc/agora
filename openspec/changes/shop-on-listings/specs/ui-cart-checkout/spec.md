## MODIFIED Requirements

### Requirement: Cart is a server-rendered page grouped by shop

`/cart` SHALL render as a server component. Items SHALL be grouped by `sellerId` into one `Card` per shop.
Each group SHALL contain: a shop header (the name of the shop from `shop`, falling back to "Shop #" followed by the first 6 characters of the
`sellerId` only when the name is empty, and a link to `/shop/<shop id>`, or with the owner id when there is no shop); one row per item with
`Image` (`aspect-square`, `getImageUrl()` with fallback), title, variant name, unit `PriceTag`,
`QuantityPicker` (min 1), line total and a remove control; and a voucher selector row that opens
`VoucherModal`. The page header SHALL show a `Breadcrumb` (Trang chủ > Giỏ hàng) on desktop and a "Xóa tất
cả" button. A sticky `OrderSummary` SHALL show subtotal, and a primary "Mua hàng" button linking to
`/checkout`, disabled with an explanatory `Alert` when the checkout kill-switch is off.

#### Scenario: Items from two shops render as two groups

- **WHEN** a buyer has items from seller A and seller B in the cart and opens `/cart`
- **THEN** two shop `Card`s are rendered, each with its own header and only that seller's item rows, and
  the summary subtotal equals the sum of all line totals
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartGroups.test.tsx` `renders one card per shop with only that shop's rows`, `apps/buyer/src/app/(shop)/cart/page.test.tsx` `groups two shops, shows real names and the summary subtotal`

#### Scenario: Shop header shows the real shop name

- **WHEN** the cart has an item from a shop named "Cửa hàng Hoa Mai"
- **THEN** that shop's group header shows "Cửa hàng Hoa Mai" linking to `/shop/<shop id>` and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartGroups.test.tsx` `shows the real shop name linking to /shop/<sellerId>`, `apps/buyer/src/lib/gateway/cart.test.ts` `two sellers -> exactly one batch call and each item gets its name`

#### Scenario: Empty shop name falls back to the short id

- **WHEN** a seller has no shop or its name is empty
- **THEN** its group header shows "Shop #" followed by the first 6 characters of the `sellerId`
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartGroups.test.tsx` `falls back to Shop #<6 chars> only for an empty name`

#### Scenario: The cart shows no invented shop data

- **WHEN** `/cart` is rendered
- **THEN** the shop header contains no rating, response rate, follower count or badge that is not returned by
  the gateway
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartGroups.test.tsx` `puts only the shop name in each shop header`

#### Scenario: Cart page is not a client component

- **WHEN** the production build of `/cart` is inspected
- **THEN** `app/cart/page.tsx` has no `"use client"` directive and the client bundle for the route
  contains only the leaf islands (quantity control, clear button, voucher modal)
- **VERIFIED BY**: `apps/buyer/src/directives.test.ts` `has no use client directive`

#### Scenario: Checkout kill-switch disables the CTA

- **WHEN** the checkout kill-switch is off and the buyer opens `/cart`
- **THEN** the "Mua hàng" button is disabled with `aria-disabled="true"` and an `Alert` explains that
  checkout is temporarily unavailable
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/cart/page.test.tsx` `disables Mua hàng and explains with an Alert when the kill-switch is off`
