## ADDED Requirements

### Requirement: A voucher below its minimum says the minimum

The checkout SHALL name the minimum spend that the quote sends for a voucher refused below it, and SHALL show the text without a number when the quote sends none.

#### Scenario: Checkout coherence: a refused voucher names its minimum spend
- **WHEN** the quote refuses a voucher below a minimum spend of 200000
- **THEN** the buyer reads the minimum as `200.000đ`
- **VERIFIED BY**: `apps/buyer/src/features/order/VoucherModal.test.tsx` `names the minimum spend of a refused voucher`

## MODIFIED Requirements

### Requirement: Vouchers are entered per scope and only valid ones are placed

The checkout payment step SHALL offer one shop-voucher field per group and one platform-voucher field, URL state `sv=<sellerId>:<CODE>` (at most one per seller) and `pv=<CODE>`. The preview request SHALL carry them as `shop_vouchers` and `platform_voucher_code`; for each `VoucherQuote` with `valid = false` the page SHALL show the Vietnamese text of its `refusal` next to its field. The confirm step and `CreateOrder` SHALL carry only codes whose quote is valid, and the frontend SHALL NOT send the legacy `voucher_code`. A shop code placed in the wrong group or the platform slot (or the reverse) is judged by the server and shown with the text of its refusal.

#### Scenario: Checkout coherence: shop and platform vouchers go to their own slots
- **WHEN** the URL has `sv=<shopA>:SHOPA10` and `pv=PLAT5`
- **THEN** the `PreviewCheckout` request has `shop_vouchers = [{seller_id: shopA, code: SHOPA10}]`, `platform_voucher_code = PLAT5`, and group A shows its shop discount and its platform share while group B shows a platform share only
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `vouchers are sent in their own slots`

#### Scenario: Checkout coherence: an invalid voucher shows its reason and no discount
- **WHEN** the preview answers `valid = false`, `refusal = VOUCHER_REFUSAL_WRONG_SELLER` for `sv=<shopB>:SHOPA10`
- **THEN** "Mã giảm giá không áp dụng cho shop này." appears next to group B's field, group B's discount shows "-" and its total equals subtotal plus shipping
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `invalid voucher shows its reason`

#### Scenario: A refused voucher shows its Vietnamese text at checkout
- **WHEN** a buyer applies an expired platform voucher, and one below its minimum spend, on the payment step
- **THEN** the platform voucher field shows "Mã giảm giá đã hết hạn." and "Đơn hàng chưa đạt giá trị tối thiểu <minimum> của mã giảm giá." with the minimum of that voucher, and the total has no discount
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/ui_checkout_flow.feature` `A refused voucher shows its Vietnamese text at checkout`

#### Scenario: Checkout coherence: only valid vouchers are placed
- **WHEN** the buyer confirms with one valid shop voucher and one invalid platform voucher
- **THEN** `checkoutAction` is called with that shop voucher and an empty platform voucher, and with no legacy `voucher_code`
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `sends only valid vouchers in scoped slots`

#### Scenario: Checkout coherence: another shop's voucher is refused for a group
- **WHEN** a buyer who is not the owner of shop A's voucher scope applies shop A's voucher code to shop B's group at checkout (forbidden scope)
- **THEN** group B shows the text of the server's refusal, its discount stays "-", and the summary total equals the sum of the group totals without that voucher
- **VERIFIED BY**: `contexts/ordering/order/internal/order/preview_test.go` `TestPreviewCheckoutRefusedVoucherGivesNoDiscount_MultishopCheckout`

#### Scenario: Checkout coherence: two shop vouchers and a platform voucher place discounted orders
- **WHEN** a buyer with items of two shops applies shop A's voucher, shop B's voucher and one platform voucher and places the order
- **THEN** each placed order's `discount_amount` equals its group's shop discount plus platform share shown at confirm, and the summary discount equals their sum
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/checkout_coherence_ui.feature` `Checkout coherence: the shown totals equal the placed orders`; `contexts/ordering/order/internal/order/multishop_checkout_test.go` `TestRunCheckoutPlacesQuotedFigures_MultishopCheckout`; `contexts/ordering/order/internal/order/preview_matches_orders_test.go` `TestPreviewTotalEqualsPlacedOrders_MultishopCheckout`
