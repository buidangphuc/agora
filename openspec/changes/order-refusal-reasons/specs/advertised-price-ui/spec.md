## MODIFIED Requirements

### Requirement: A price change at checkout is explained and recoverable

WHEN `checkoutAction` receives a refusal with `ErrorInfo.reason` `PRICE_CHANGED` of domain `team-order`, the system SHALL return a failure flagged `priceChanged` with the fixed Vietnamese message, SHALL revalidate `/cart` and `/checkout`, and SHALL NOT report success or fire the `purchase` event. The checkout page SHALL then show the message and the re-priced lines and total, and the buyer SHALL be able to place the order again at the new price. The message text SHALL NOT decide the outcome.

#### Scenario: Advertised price: action maps the price-changed refusal
- **WHEN** `createOrder` rejects with a `ConnectError` of code `FailedPrecondition` and `ErrorInfo.reason` `PRICE_CHANGED`, whatever its message says
- **THEN** `checkoutAction` returns `{ ok: false, priceChanged: true }` with the message "Giá một số sản phẩm trong giỏ đã thay đổi. Giỏ hàng đã được cập nhật, vui lòng kiểm tra tổng tiền mới rồi đặt hàng lại." and revalidates `/cart` and `/checkout`
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `maps price changed to a refresh-worthy failure`

#### Scenario: Advertised price: another failed precondition keeps the generic error
- **WHEN** `createOrder` rejects with `FailedPrecondition` and another reason, or with no reason and the text "price changed"
- **THEN** `checkoutAction` returns `{ ok: false }` without `priceChanged` and without any server text
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `other failed preconditions are not price changes`

#### Scenario: Advertised price: the form refreshes and unlocks after a price change
- **WHEN** `checkoutAction` returns `priceChanged: true` in `PlaceOrderForm`
- **THEN** the alert shows the price-changed message, `router.refresh()` is called once, the place-order button is enabled again, and no `purchase` event is tracked
- **VERIFIED BY**: `team-frontend/src/features/order/PlaceOrderForm.test.tsx` `price changed refreshes the summary and unlocks`

#### Scenario: Advertised price: the buyer sees the new total and places again
- **WHEN** a buyer carts a flash-priced listing, the campaign is switched off, and the buyer places the order from the confirm step
- **THEN** no order exists for the buyer, the page shows the Vietnamese price-changed message and a total built from the regular price, and placing the order again creates one order whose `total_amount` equals that total
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/advertised_price_ui.feature` `Advertised price: the buyer sees the new total and places again`

#### Scenario: Advertised price: a sale that started after add is also explained
- **WHEN** a buyer's cart holds a line at the regular price and a flash campaign then starts for it, and the buyer places the order
- **THEN** the same message is shown, no order exists, and the refreshed total uses the sale price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutSaleStartedRefusedAndRepriced`

#### Scenario: Advertised price: an anonymous visitor is redirected from checkout
- **WHEN** an anonymous visitor opens `/checkout`
- **THEN** the response redirects to `/login`, and no cart, shipping fee or price-changed message is rendered
- **VERIFIED BY**: `team-frontend/src/app/(checkout)/checkout/(summary)/page.test.tsx` `Checkout coherence: an anonymous visitor cannot reach checkout or pay pages: guest is redirected to login without any call`

#### Scenario: Advertised price: other errors from CreateOrder do not touch the cart
- **WHEN** `createOrder` rejects with `Unavailable`
- **THEN** `checkoutAction` returns `{ ok: false }` without `priceChanged` and `revalidatePath` is not called for `/cart`
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `unavailable keeps the generic error and leaves the cart`
