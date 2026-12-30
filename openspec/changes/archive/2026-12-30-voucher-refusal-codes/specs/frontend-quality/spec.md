## REMOVED Requirements

### Requirement: Server actions never show backend error text

**Reason**: One scenario fixed that the reason of a refused voucher is shown as the backend wrote it. Each refusal now has its own Vietnamese text; the other scenarios are unchanged.

**Migration**: Replaced by "Server actions show no backend text for an error or a refused voucher" in this capability.

## ADDED Requirements

### Requirement: Server actions show no backend text for an error or a refused voucher

The server actions of the buyer and seller apps SHALL choose the text of an `order` refusal by `ErrorInfo.reason` of domain `order` and SHALL NOT decide anything on the message text of an `order` error. Any error without its own Vietnamese text SHALL be shown as "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại."; the backend message of an error SHALL NOT reach the user. Two error texts that the backend writes for users stay: the deletion blocker of `requestDeletionAction` and the Vietnamese refusal of `redeemReferralAction`. A voucher preview that answers `valid = false` is not an error: the cart voucher dialog and the checkout voucher fields SHALL show the Vietnamese text of its `refusal`, one text per value of `VoucherRefusal`, and "Mã giảm giá không hợp lệ." for a value that the build does not know. A preview call that fails SHALL be shown as `VOUCHER_REFUSAL_UNAVAILABLE`, and a blank code SHALL be refused as `VOUCHER_REFUSAL_CODE_REQUIRED` without a call.

#### Scenario: Action errors: a buyer sees the text of the refusal reason
- **WHEN** `checkoutAction` is refused with `OUT_OF_STOCK`, `OWN_LISTING`, `VOUCHER_REJECTED`, `RESERVATION_LOST` or `CHECKOUT_DISABLED` and any message text
- **THEN** it returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `shows its own text`

#### Scenario: Action errors: an order service without reasons gets the generic message
- **WHEN** an order service that does not send reasons yet refuses a checkout with only the text "price changed", "address changed" or "address not found"
- **THEN** `checkoutAction` returns the generic message and no recovery flag
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `gets the generic message`

#### Scenario: Action errors: a reason of another service is ignored
- **WHEN** a refusal carries reason `PRICE_CHANGED` with domain `payment`
- **THEN** `checkoutAction` returns the generic message without `priceChanged`
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `a reason of another service is not read as an order reason`

#### Scenario: Action errors: a seller sees the text of the refusal reason
- **WHEN** a return change is refused with `RETURN_STATUS_NOT_ALLOWED` or `ORDER_NOT_PAID_ONLINE`
- **THEN** the seller action returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `shows its own text`

#### Scenario: Action errors: an unexpected save error hides the backend text
- **WHEN** `saveListingAction` fails with an unknown error "db exploded"
- **THEN** it returns the generic message and the text "db exploded" is not shown
- **VERIFIED BY**: `apps/seller/src/features/listing/actions.test.ts` `an unknown save error returns the generic message, never err.message`

#### Scenario: Action errors: a voucher refusal is shown in Vietnamese
- **WHEN** `previewVoucherAction` answers `valid = false` with `VOUCHER_REFUSAL_EXPIRED`
- **THEN** the voucher dialog shows "Mã giảm giá đã hết hạn." in the field error and the toast
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `V28b: a refusal other than inactive has its own Vietnamese text`

#### Scenario: Action errors: every voucher refusal has its own text
- **WHEN** the text of each value of `VoucherRefusal`, of the unspecified value and of an unknown number is read
- **THEN** every named value has its own Vietnamese text, and the other two show "Mã giảm giá không hợp lệ."
- **VERIFIED BY**: `packages/web/contract/src/views/voucher-refusals.test.ts` `has its own Vietnamese text for every refusal of the contract`, `shows the generic text for a refusal that this build does not know`

#### Scenario: Action errors: a voucher that cannot be checked says so
- **WHEN** the preview call fails, and when the buyer sends a blank code
- **THEN** the first is refused as `VOUCHER_REFUSAL_UNAVAILABLE` without the message of the error, and the second as `VOUCHER_REFUSAL_CODE_REQUIRED` with no call
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/promotion.test.ts` `a failed check says that the voucher could not be checked, never err.message`, `apps/buyer/src/features/voucher/actions.test.ts` `refuses a blank code with CODE_REQUIRED and makes no call`
