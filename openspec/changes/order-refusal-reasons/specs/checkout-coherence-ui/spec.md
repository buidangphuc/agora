## MODIFIED Requirements

### Requirement: Checkout shows one group per shop with server figures

The checkout page SHALL obtain every figure from `OrderService.PreviewCheckout` (request: `address_id`, `item_ids`, shop vouchers, platform voucher) and SHALL render one group per `CheckoutGroupQuote` showing items subtotal, shipping (or "Freeship" when `is_free_shipping`), shop discount, platform-voucher share, group total and its delivery date, plus a summary whose subtotal, shipping, discount and total are the response totals. The page SHALL NOT sum, prorate or apply a free-shipping threshold itself. IF `PreviewCheckout` fails THEN the page SHALL fail to `error.tsx` and SHALL NOT show a total; IF it answers FAILED_PRECONDITION "cart is empty" THEN the page SHALL redirect to `/cart`.

#### Scenario: Checkout coherence: two shops show two groups with their own shipping
- **WHEN** a buyer with an address in "Đà Nẵng" opens checkout for items of shop A (300000) and shop B (300000) and the server answers two groups each with `items_subtotal = 300000`, `shipping_fee = 35000`, `is_free_shipping = false`
- **THEN** two groups render, each showing 300.000 and 35.000 (no "Freeship"), and the summary shipping row shows the response `shipping_fee` 70000 and the total row shows the response `total_amount` 670000
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `two shops show two groups with their own shipping`

#### Scenario: Checkout coherence: free shipping is decided per group
- **WHEN** the server answers one group with `items_subtotal = 500000`, `is_free_shipping = true` and another with `items_subtotal = 300000`, `shipping_fee = 35000`
- **THEN** the first group shows "Freeship" and the second shows 35.000, and the summary shipping equals the response value 35000
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `free shipping is decided per group`

#### Scenario: Checkout coherence: the frontend adds nothing up
- **WHEN** the server answers group totals whose sum differs from the response `total_amount` (a deliberately inconsistent stub)
- **THEN** the summary total row shows the response `total_amount` unchanged, proving no client arithmetic is applied
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `summary shows the response totals unchanged`

#### Scenario: Checkout coherence: a failed preview shows no total
- **WHEN** `PreviewCheckout` fails with UNAVAILABLE
- **THEN** the page throws to `error.tsx` and no total, shipping fee or group is rendered
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `a failed preview raises and shows no total`

#### Scenario: Checkout coherence: an empty preview selection returns to the cart
- **WHEN** `PreviewCheckout` fails with `ErrorInfo.reason` `CART_EMPTY` of domain `team-order`, whatever the message says
- **THEN** the page redirects to `/cart`
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `cart is empty redirects to the cart`

#### Scenario: Checkout coherence: the shown totals equal the placed orders
- **WHEN** a buyer with items from two shops opens checkout, reads the summary total and places the order
- **THEN** two orders exist and the sum of their `total_amount` equals the summary total shown before placing
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/checkout_coherence_ui.feature` `Checkout coherence: the shown totals equal the placed orders`

### Requirement: An order is placed only at the address the buyer saw

The confirm step SHALL display `PreviewCheckout.shipping_address` and `PlaceOrderForm` SHALL send it as `confirmed_address` together with `address_id`. `checkoutAction` SHALL choose by `ErrorInfo.reason` of domain `team-order`, never by the message text: it SHALL map `ADDRESS_CHANGED` to `addressChanged: true` with a fixed message, `ADDRESS_NOT_FOUND` to a fixed message with a link to the address step, and UNAVAILABLE to a fixed retry message; `PlaceOrderForm` SHALL on `addressChanged` release the lock and call `router.refresh()`. Every other known reason SHALL have its own fixed Vietnamese text, and an unknown or missing reason SHALL show the generic message. Address fields SHALL NOT appear in the URL, analytics events or logs.

#### Scenario: Checkout coherence: the confirmed address is sent with the order
- **WHEN** the buyer presses "Đặt hàng" with the preview address shown at confirm
- **THEN** `checkoutAction` receives `addressId` and `confirmedAddress` equal to `shipping_address`
- **VERIFIED BY**: `team-frontend/src/features/order/PlaceOrderForm.test.tsx` `sends the confirmed address`

#### Scenario: Checkout coherence: an edited address is refused and refreshed
- **WHEN** `CreateOrder` fails with `ErrorInfo.reason` `ADDRESS_CHANGED` of domain `team-order`
- **THEN** the action returns `addressChanged: true` with the fixed message, no `purchase` event is tracked, the form is unlocked and `router.refresh()` is called once
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `maps address changed`

#### Scenario: Checkout coherence: a missing address is explained
- **WHEN** `CreateOrder` fails with `ErrorInfo.reason` `ADDRESS_NOT_FOUND` of domain `team-order` (including a buyer who has addresses but no default and sent an empty `address_id`; the server never falls back to the first address)
- **THEN** the action returns the fixed message and the form offers a link to the address step; no other reason is mapped to it
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `maps address not found and leaves other preconditions generic`

#### Scenario: Checkout coherence: an identity outage asks the buyer to retry
- **WHEN** `CreateOrder` fails with UNAVAILABLE
- **THEN** the action returns the fixed retry message, the form unlocks and the Idempotency-Key is kept for the retry
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `maps unavailable to a retry message`

#### Scenario: Checkout coherence: an anonymous visitor cannot reach checkout or pay pages
- **WHEN** an anonymous visitor opens `/checkout?step=confirm` or `/checkout/pay/<id>`
- **THEN** the response redirects to `/login` and no `PreviewCheckout`, `CreateOrder` or `CreatePayment` call is made
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `guest is redirected to login without any call`
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `guest is redirected to login before any payment call`

#### Scenario: Checkout coherence: an edit after confirm shows the new address
- **WHEN** a buyer reaches confirm, the address is edited through the address API, and the buyer presses "Đặt hàng"
- **THEN** no order is created, the page shows the edited address and a message that the address changed, and a second press places the order at the edited address
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `Checkout coherence: the frontend adds nothing up: confirm step shows the preview address and the groups`
