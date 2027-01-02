## MODIFIED Requirements

### Requirement: "Mua ngay" checks out only the line it added

After a successful `AddToCart` from the PDP the "Mua ngay" action SHALL open `/checkout?items=<id>` where `<id>` is the cart line whose listing and variant match the added variant in the `AddToCartResponse` cart. When that line already existed, the quantity checked out SHALL be its merged quantity. IF the response holds no matching line THEN the buyer SHALL stay on the PDP with an error message and no navigation SHALL happen. The inline panel and the mobile buy bar SHALL behave the same.

#### Scenario: Cart selection: Mua ngay opens checkout with the new line only
- **WHEN** a buyer with 2 lines in the cart presses "Mua ngay" on a listing variant that is not in the cart
- **THEN** `/checkout?items=<new line id>` opens and the checkout lists only the new line
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `buy now navigates with the added line id`

#### Scenario: Cart selection: Mua ngay on an existing line checks out the merged quantity
- **WHEN** the cart already holds the variant with quantity 2 and the buyer presses "Mua ngay" with quantity 1
- **THEN** the checkout shows that line with quantity 3 and no other cart line
- **VERIFIED BY**: `contexts/ordering/order/internal/store/bundle_lines_test.go` `TestBundlePlainAddItemUnchanged`

#### Scenario: Cart selection: the action returns the matching line id
- **WHEN** `addToCartAction("L", "V", 1)` gets a cart with lines (L,V) and (L,W) from the gateway
- **THEN** it returns `ok` with `data.itemId` equal to the id of the (L,V) line
- **VERIFIED BY**: `apps/buyer/src/features/cart/actions.test.ts` `returns the id of the added line`

#### Scenario: Cart selection: a listing without variants matches the empty variant id
- **WHEN** `addToCartAction("L", undefined, 1)` gets a cart whose line for L has an empty variant id
- **THEN** it returns `data.itemId` equal to that line's id
- **VERIFIED BY**: `apps/buyer/src/features/cart/actions.test.ts` `matches a line without a variant`

#### Scenario: Cart selection: Mua ngay does not fall back to the whole cart
- **WHEN** the `AddToCartResponse` cart holds no line for the added listing and variant
- **THEN** the action returns `ok: false`, the buyer stays on the listing page, a message in place is shown and `router.push` is not called
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `buy now with no matching line stays on the page`

#### Scenario: Cart selection: a failed add shows the error and does not navigate
- **WHEN** `AddToCart` fails with an error on "Mua ngay"
- **THEN** the existing message in place is shown, the buyer stays on the listing page and no checkout URL is opened
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `failed add does not navigate`

#### Scenario: Cart selection: an anonymous visitor pressing Mua ngay is sent to login
- **WHEN** an anonymous visitor presses "Mua ngay" and `AddToCart` answers Unauthenticated
- **THEN** the visitor is sent to the login page with the listing as return path and no checkout URL is opened
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `anonymous buy now goes to login`

#### Scenario: Cart selection: the mobile buy bar uses the same path
- **WHEN** the buyer presses "Mua ngay" in the mobile buy bar
- **THEN** it navigates to `/checkout?items=<added line id>` exactly as the inline panel does
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `buy bar buy now uses the same selection`

#### Scenario: Cart selection: Mua ngay checks out only that line end to end
- **WHEN** a buyer with 2 other lines in the cart presses "Mua ngay" on a PDP and places the order
- **THEN** one order with only the new line is created and `/cart` still lists the 2 earlier lines
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `Cart selection: Mua ngay opens checkout with the new line only - buy now navigates with the added line id`; `apps/buyer/src/features/cart/actions.test.ts` `Cart selection: the action returns the matching line id - returns the id of the added line`; `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `Cart selection: placing the order sends the selected ids: confirm step submits only the selected lines`
