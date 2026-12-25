## MODIFIED Requirements

### Requirement: Vouchers are selected through a VoucherModal

The voucher selector SHALL open a `Modal` containing a code `Input` inside a `FormItem` with an "Áp dụng"
`Button`, the sellers' available vouchers (from the existing voucher read) as selectable `Radio` cards, and
an `Empty` state when there are none. Applying SHALL call `previewVoucherAction(code, subtotal, sellerId)`;
the discount SHALL come from that response and SHALL never be computed in the browser. An invalid code SHALL
show the Vietnamese text of the refusal in the `FormItem` error and an error toast and SHALL leave any previously applied voucher
unchanged. An applied voucher SHALL show as a `Tag` with a remove control.

#### Scenario: Valid code applies a discount

- **WHEN** the buyer enters "SAVE10" in the `VoucherModal` and presses "Áp dụng"
- **THEN** the button shows loading while pending, the modal closes, a success toast is shown, the summary
  discount row (`data-testid="voucher-discount"`) shows the server-provided amount and the total
  (`data-testid="order-total"`) is reduced by it
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `applies a valid code: loading, server discount, toast, closes, sets ?voucher=`, `apps/buyer/src/app/(shop)/cart/page.test.tsx` `applies a server-previewed voucher to the summary and keeps it out of the checkout link`, `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestComputeDiscount`, `contexts/growth/promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReservePreviewEchoesScope`, `apps/buyer/src/lib/gateway/promotion.contract.test.ts` `previewVoucher maps a valid answer`

#### Scenario: Invalid code is rejected with a reason

- **WHEN** the buyer enters "BOGUS-NOPE-999" and presses "Áp dụng"
- **THEN** the `FormItem` shows the text of the refusal returned by the server, an error toast is shown, no discount is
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
