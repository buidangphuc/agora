## MODIFIED Requirements

### Requirement: Cart mutations show pending, disabled and toast feedback

Changing quantity, removing an item and clearing the cart SHALL be Server Actions returning
`{ ok, error?, data? }` and calling `revalidatePath`. While an action is pending the affected controls SHALL
be disabled with a loading indicator and the page SHALL NOT mirror cart data in client state. A success
SHALL show a success or info toast; a failure SHALL show a message in place and leave the displayed quantity at
its server value.

#### Scenario: Increasing quantity shows pending and then the new total

- **WHEN** the buyer clicks the increase button of a `QuantityPicker`
- **THEN** that picker and the remove button are disabled with `aria-busy="true"` until the action settles,
  and afterwards the quantity, line total and summary subtotal show the server values
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartQuantityControl.test.tsx` `disables picker and remove with aria-busy while an update is pending`, `apps/buyer/src/features/cart/CartGroups.test.tsx` `renders unit price, variant and the line total`, `apps/buyer/src/lib/gateway/cart.test.ts` `updateCartItem and removeFromCart forward ids/quantities`, `contexts/ordering/order/internal/rpc/bundle_cart_test.go` `TestCartBundleTagDropOverWire`

#### Scenario: A failed quantity update is reported and not applied

- **WHEN** `updateCartItemAction` returns `ok:false` (for example insufficient stock)
- **THEN** a message in place with the reason is shown, the quantity returns to its previous server value, and
  the picker is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartQuantityControl.test.tsx` `reports a failed update with an error toast and keeps the server quantity`

#### Scenario: Clearing the cart shows the empty state

- **WHEN** the buyer clicks "Xóa tất cả" and the action succeeds
- **THEN** the button was disabled and loading while pending, an info toast is shown, and the page renders
  the `Empty` state with a "Tiếp tục mua sắm" link to `/`
- **VERIFIED BY**: `apps/buyer/src/features/cart/actions.test.ts` `clearCartAction clears and revalidates`

#### Scenario: Quantity cannot go below the minimum

- **WHEN** a cart item has quantity 1 and the buyer presses decrease
- **THEN** the decrease control is disabled and no action is called
- **VERIFIED BY**: `apps/buyer/src/features/cart/CartQuantityControl.test.tsx` `cannot go below the minimum quantity and calls no action`

### Requirement: Vouchers are selected through a VoucherModal

The voucher selector SHALL open a `Modal` containing a code `Input` inside a `FormItem` with an "Áp dụng"
`Button`, the sellers' available vouchers (from the existing voucher read) as selectable `Radio` cards, and
an `Empty` state when there are none. Applying SHALL call `previewVoucherAction(code, subtotal, sellerId)`;
the discount SHALL come from that response and SHALL never be computed in the browser. An invalid code SHALL
show the Vietnamese text of the refusal in the `FormItem` error and a message in place and SHALL leave any previously applied voucher
unchanged. An applied voucher SHALL show as a `Tag` with a remove control.

#### Scenario: Valid code applies a discount

- **WHEN** the buyer enters "SAVE10" in the `VoucherModal` and presses "Áp dụng"
- **THEN** the button shows loading while pending, the modal closes, a success toast is shown, the summary
  discount row (`data-testid="voucher-discount"`) shows the server-provided amount and the total
  (`data-testid="order-total"`) is reduced by it
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `applies a valid code: loading, server discount, toast, closes, sets ?voucher=`, `apps/buyer/src/app/(shop)/cart/page.test.tsx` `applies a server-previewed voucher to the summary and keeps it out of the checkout link`, `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestComputeDiscount`, `contexts/growth/promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReservePreviewEchoesScope`, `apps/buyer/src/lib/gateway/promotion.contract.test.ts` `previewVoucher maps a valid answer`

#### Scenario: Invalid code is rejected with a reason

- **WHEN** the buyer enters "BOGUS-NOPE-999" and presses "Áp dụng"
- **THEN** the `FormItem` shows the text of the refusal returned by the server, a message in place is shown, no discount is
  applied and the modal stays open
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `rejects an invalid code with the reason, keeps the modal open and applies nothing`

#### Scenario: A refused voucher shows its Vietnamese text in the cart dialog

- **WHEN** a buyer applies an expired platform voucher, and one below its minimum spend, in the `VoucherModal`
- **THEN** the modal stays open with "Mã giảm giá đã hết hạn." and "Đơn hàng chưa đạt giá trị tối thiểu của mã giảm giá.",
  and no voucher is applied
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/ui_cart_page.feature` `A refused voucher shows its Vietnamese text in the cart dialog`

#### Scenario: Voucher modal traps focus and closes with Escape

- **WHEN** the `VoucherModal` is open and the buyer presses Tab repeatedly and then Escape
- **THEN** focus stays inside the modal while open, and Escape closes it and returns focus to the voucher
  selector that opened it
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `traps focus while open and Escape closes it returning focus to the selector`

#### Scenario: No available vouchers

- **WHEN** no vouchers are available and the modal is opened
- **THEN** an `Empty` block is shown and the manual code input remains usable
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `shows an Empty block when there are no vouchers and keeps the code input usable`

### Requirement: Placing an order is protected against double submit

The "Đặt hàng" button on the Xác nhận step SHALL be disabled and show `isLoading` (`aria-busy="true"`,
`aria-disabled="true"`, width preserved) from the moment it is activated until `checkoutAction` settles. A
synchronous in-flight lock SHALL make any activation while a request is in flight a no-op, including a
second click in the same tick and Enter key submission. After a successful result the button SHALL stay
disabled until navigation completes. After a failed result or a thrown error it SHALL become enabled again.
One user action SHALL result in exactly one `checkoutAction` call and one created order.

#### Scenario: Rapid double click creates one order

- **WHEN** the buyer double-clicks "Đặt hàng" within the same tick
- **THEN** `checkoutAction` is called exactly once and exactly one order exists for the buyer
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `a same-tick double click calls checkoutAction exactly once and tracks one purchase`

#### Scenario: Button is disabled while pending

- **WHEN** "Đặt hàng" is clicked and the action has not yet resolved
- **THEN** the button is disabled, shows a spinner, has `aria-busy="true"` and the same width as before, and
  the Back link and Stepper navigation are disabled
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `completed checkout steps stop being links while the order is in flight`

#### Scenario: Enter key cannot bypass the guard

- **WHEN** the order is pending and the buyer presses Enter inside the confirm form
- **THEN** no second `checkoutAction` call is made
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `Enter in the form cannot bypass the guard while pending`

#### Scenario: Button stays locked after success

- **WHEN** `checkoutAction` returns `ok:true` and navigation to the payment or orders page is in progress
- **THEN** the button remains disabled and no further `checkoutAction` call can be made
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `stays locked after success: no further call can be made`

#### Scenario: Button is re-enabled after failure

- **WHEN** `checkoutAction` returns `ok:false`
- **THEN** the button is enabled again and an error `Alert` and a message in place are shown
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `is re-enabled after a failure and shows the saga Alert with recovery actions`
