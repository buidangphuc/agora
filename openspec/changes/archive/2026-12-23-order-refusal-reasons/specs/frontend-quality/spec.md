## ADDED Requirements

### Requirement: Server actions never show backend error text

The server actions of the buyer and seller apps SHALL choose the text of a team-order refusal by `ErrorInfo.reason` of domain `team-order` and SHALL NOT decide anything on the message text of a team-order error. Any error without its own Vietnamese text SHALL be shown as "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại."; the backend message of an error SHALL NOT reach the user. Two error texts that the backend writes for users stay: the deletion blocker of `requestDeletionAction` and the Vietnamese refusal of `redeemReferralAction`. A voucher preview that answers `valid = false` is not an error: the cart voucher dialog and the checkout voucher fields SHALL keep showing its `reason` as team-promotion or team-order wrote it, except `inactive`, which has its own text; an empty `reason` in the cart voucher dialog shows "Mã giảm giá không hợp lệ.".

#### Scenario: Action errors: a buyer sees the text of the refusal reason
- **WHEN** `checkoutAction` is refused with `OUT_OF_STOCK`, `OWN_LISTING`, `VOUCHER_REJECTED`, `RESERVATION_LOST` or `CHECKOUT_DISABLED` and any message text
- **THEN** it returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `shows its own text`

#### Scenario: Action errors: an order service without reasons gets the generic message
- **WHEN** an order service that does not send reasons yet refuses a checkout with only the text "price changed", "address changed" or "address not found"
- **THEN** `checkoutAction` returns the generic message and no recovery flag
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `gets the generic message`

#### Scenario: Action errors: a reason of another service is ignored
- **WHEN** a refusal carries reason `PRICE_CHANGED` with domain `team-payment`
- **THEN** `checkoutAction` returns the generic message without `priceChanged`
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `a reason of another service is not read as an order reason`

#### Scenario: Action errors: a seller sees the text of the refusal reason
- **WHEN** a return change is refused with `RETURN_STATUS_NOT_ALLOWED` or `ORDER_NOT_PAID_ONLINE`
- **THEN** the seller action returns the fixed Vietnamese text of that reason
- **VERIFIED BY**: `team-frontend-seller/src/features/seller/returnActions.test.ts` `shows its own text`

#### Scenario: Action errors: an unexpected save error hides the backend text
- **WHEN** `saveListingAction` fails with an unknown error "db exploded"
- **THEN** it returns the generic message and the text "db exploded" is not shown
- **VERIFIED BY**: `team-frontend-seller/src/features/listing/actions.test.ts` `an unknown save error returns the generic message, never err.message`

#### Scenario: Action errors: a voucher preview reason is still shown as written
- **WHEN** `previewVoucherAction` answers `valid = false` with a reason other than `inactive`
- **THEN** the voucher dialog shows that reason in the field error and the toast
- **VERIFIED BY**: `team-frontend/src/features/voucher/VoucherModal.test.tsx` `V28b: a reason other than inactive keeps its text`
