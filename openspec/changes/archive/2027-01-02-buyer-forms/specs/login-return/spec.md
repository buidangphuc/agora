## MODIFIED Requirements

### Requirement: Guest add-to-cart and buy-now route to login with the product page

When `addToCartAction` receives `Code.Unauthenticated` from the gateway it SHALL resolve `{ ok: false, error, unauthenticated: true }`. On that result `PurchaseProvider` SHALL, for both "Thêm vào giỏ" and "Mua ngay", navigate to `loginPath("/listing/<listingId>?variant=<selectedVariantId>")`, omitting the `variant` parameter when the listing has no selected variant id. It SHALL NOT show the generic message in place, track `add_to_cart`, or replay the add after login. After a buy-now login the shopper lands on the PDP with no replay and not on checkout.

#### Scenario: Guest add-to-cart goes to login with the variant
- **WHEN** a guest on `/listing/abc?variant=v2` clicks "Thêm vào giỏ" and the gateway answers Unauthenticated
- **THEN** the browser navigates to `/login?returnUrl=%2Flisting%2Fabc%3Fvariant%3Dv2`
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `guest add to cart routes to login with the PDP and variant, no toast, no tracking`

#### Scenario: Guest buy-now goes to login, then lands on the PDP
- **WHEN** a guest clicks "Mua ngay" and the gateway answers Unauthenticated, then logs in
- **THEN** the browser navigates to the login URL for the PDP, `/checkout` is never visited, and after login the browser lands on `/listing/<id>?variant=<v>` with zero `addToCart` RPCs issued
- **VERIFIED BY**: e2e `e2e/tests/e2e/features/auth/login_return.feature` `Guest buy-now goes to login, then lands on the PDP`; unit `PurchasePanel.test.tsx` `guest buy now routes to login`

#### Scenario: Listing without variants omits the variant parameter
- **WHEN** a guest clicks "Thêm vào giỏ" on `/listing/abc` whose selected variant id is empty
- **THEN** the browser navigates to `/login?returnUrl=%2Flisting%2Fabc`
- **VERIFIED BY**: `PurchasePanel.test.tsx` `guest add without variant` (needs a variant-less fixture listing; unit coverage)

#### Scenario: Other cart errors keep the toast
- **WHEN** the gateway answers `FailedPrecondition` (out of stock) to add-to-cart
- **THEN** the message in place is shown, no navigation happens and the result has no `unauthenticated` flag
- **VERIFIED BY**: `apps/buyer/src/features/cart/actions.test.ts` `non-auth errors stay generic` (out-of-stock state is not reliably producible end to end)

#### Scenario: Add-to-cart is not replayed after login
- **WHEN** a guest returns to `/listing/abc?variant=v2` after logging in
- **THEN** zero `addToCart` RPCs are issued until the shopper clicks "Thêm vào giỏ" again, and the cart item count is unchanged
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `returning to the page after login adds nothing until the shopper clicks again`

#### Scenario: Signed-in shopper is unaffected
- **WHEN** a signed-in shopper clicks "Thêm vào giỏ" and the gateway succeeds
- **THEN** the success toast is shown and no navigation to `/login` occurs
- **VERIFIED BY**: `PurchasePanel.test.tsx` `signed-in add still succeeds`
