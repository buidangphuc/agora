## MODIFIED Requirements

### Requirement: Cancel is offered only where the backend allows it and sends a reason code

The buyer order detail SHALL offer "Hủy đơn" only for PENDING and PAID orders; a SHIPPED order SHALL offer "Yêu cầu trả hàng" and "Đã nhận được hàng" instead, and only once its parcel is delivered, and COMPLETED and CANCELLED orders SHALL offer no cancel. The cancel dialog SHALL send the label and a `CancelReason` code chosen from a fixed table (`changed_mind`, `wrong_address`, `wrong_item`, `damaged`, `delivery_delay`); the UI SHALL NOT be able to send `CANCEL_REASON_PAYMENT_EXPIRED` or `CANCEL_REASON_ADMIN_FORCE_FAIL`.

#### Scenario: Order lifecycle: cancel is offered only for pending and paid orders
- **WHEN** the buyer order detail is rendered for orders in PENDING, PAID, SHIPPED, COMPLETED and CANCELLED
- **THEN** "Hủy đơn" is present for exactly PENDING and PAID and absent for the other three
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `cancel only for pending and paid`

#### Scenario: Order lifecycle: a shipped order offers receipt and return instead of cancel
- **WHEN** the buyer order detail is rendered for a delivered SHIPPED order
- **THEN** "Hủy đơn" is absent and "Yêu cầu trả hàng" and "Đã nhận được hàng" are present
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `shipped offers receipt and return`

#### Scenario: Order lifecycle: receipt and return wait for delivery

- **WHEN** the detail and the list show a SHIPPED order that is not delivered
- **THEN** neither "Đã nhận được hàng" nor "Yêu cầu trả hàng" is offered
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a shipped order offers receipt and return only after delivery`; `apps/buyer/src/features/order/OrderList.test.tsx` `a row offers receipt only after delivery`; `apps/buyer/src/features/order/domain/lifecycle.test.ts` `no receipt before delivery`

#### Scenario: Order lifecycle: cancel sends the reason code with the label
- **WHEN** `cancelOrderAction("o1", "wrong_item")` runs
- **THEN** `cancelOrder` is called once with id "o1", an empty reason text and `CancelReason.WRONG_ITEM`, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code`

#### Scenario: Order lifecycle: an unknown cancel reason is refused before any call
- **WHEN** `cancelOrderAction` receives "payment_expired", "admin_force_fail" or any value outside the five options
- **THEN** it returns `{ ok: false, error: "Lý do hủy không hợp lệ." }` and `cancelOrder` is never called
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `unknown cancel reason is refused`

#### Scenario: Order lifecycle: a refused cancel keeps the dialog open with the server error
- **WHEN** the buyer confirms a cancel and the server answers `FAILED_PRECONDITION`
- **THEN** a message in place shows the error text of the action, the dialog stays open and "Xác nhận hủy đơn" is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `a refused cancel keeps the dialog open`

#### Scenario: Order lifecycle: cancelling an order that is not the buyer's is refused
- **WHEN** a buyer submits `cancelOrderAction` for another buyer's order and the server answers `PERMISSION_DENIED`
- **THEN** the action returns `{ ok: false }` with the generic message and revalidates nothing
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel of a foreign order is refused`

#### Scenario: Order lifecycle: the buyer cancels a paid order with a reason
- **WHEN** a buyer cancels a PAID order choosing "Sản phẩm bị lỗi / hư hỏng" in the dialog
- **THEN** the detail shows "Đã hủy" and `GetOrder` returns `cancel_reason = CANCEL_REASON_DAMAGED`
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `the dialog sends the chosen option value, not the label (Order lifecycle: cancel sends the reason code with the label)`; `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code (Order lifecycle: cancel sends the reason code with the label)`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `cancel calls cancelOrderAction once and the badge follows the revalidated order`; `apps/buyer/src/lib/gateway/orders.test.ts` `Order lifecycle: cancel sends the reason code with the label`; `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_PaidOrderRestoresStock`; `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresChosenReason`

#### Scenario: Order lifecycle: a wrong address has its own reason
- **WHEN** the buyer picks "Tôi nhập sai địa chỉ nhận hàng" and confirms
- **THEN** `cancelOrder` is called with `CancelReason.WRONG_ADDRESS`, and the choice for a changed mind does not name the address
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code for`

### Requirement: Payment deadline and retry

An online-pay PENDING order with `payment_due_at` SHALL show "Hạn thanh toán: <date time>" and, while `now < payment_due_at`, a "Thanh toán lại" link to `/checkout/pay/{id}` on the order list and the order detail. At or after `payment_due_at` the link SHALL be replaced by "Đã hết hạn thanh toán". A COD order SHALL show neither. The pay page SHALL offer "Thanh toán" for a PENDING online order, whether its last payment failed or none was started, show "Đơn hàng đã hết hạn thanh toán" with no pay action for an expired order, render a non-PENDING order's state (paid or cancelled) without any payment call, never make a call for an order the buyer cannot read, and never state that a failed payment cancelled the order.

#### Scenario: Order lifecycle: an unpaid online order shows its deadline and the retry link
- **WHEN** the order list and the order detail are rendered for a PENDING MOCK_MOMO order with `payment_due_at` one hour after now
- **THEN** each shows "Hạn thanh toán:" with that time and a "Thanh toán lại" link whose href is `/checkout/pay/{id}`, and neither contains "Thanh toán ngay"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `unpaid online order shows deadline and retry link`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `unpaid online order shows deadline and retry link`

#### Scenario: Order lifecycle: a COD order shows no deadline and no pay action
- **WHEN** the order list and detail are rendered for a PENDING COD order
- **THEN** neither contains "Hạn thanh toán" nor "Thanh toán lại" nor "Đã hết hạn thanh toán"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `cod order has no deadline or pay action`

#### Scenario: Order lifecycle: the pay action disappears at the deadline instant
- **WHEN** the order list is rendered for a PENDING online order at 1 ms before `payment_due_at` and again at exactly `payment_due_at`
- **THEN** the first shows "Thanh toán lại" and the second shows "Đã hết hạn thanh toán" and no "Thanh toán lại"
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `canPayAgain flips at the deadline instant`; `apps/buyer/src/features/order/OrderList.test.tsx` `pay link becomes expiry text at the deadline instant`

#### Scenario: Order lifecycle: an order with no deadline keeps its pay action
- **WHEN** a PENDING online order has no `payment_due_at` (placed before the lifecycle release)
- **THEN** `canPayAgain` is true and no "Hạn thanh toán" text is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `legacy order without deadline can still be paid`; `apps/buyer/src/features/order/OrderList.test.tsx` `legacy order without deadline shows no deadline text`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `legacy order without deadline shows no deadline text`

#### Scenario: Order lifecycle: the pay page opens a transaction when none exists
- **WHEN** the buyer opens `/checkout/pay/{id}` of a PENDING MOCK_MOMO order before its deadline and `GetPayment` finds no transaction
- **THEN** the page shows the amount and "Thanh toán", and starts a payment only when the button is pressed
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order without a transaction can be paid`

#### Scenario: Order lifecycle: the pay page reuses a failed transaction
- **WHEN** the buyer opens the pay page of a PENDING order whose transaction is FAILED and the deadline is in the future
- **THEN** the page shows "Đơn hàng vẫn được giữ đến" with the deadline, and "Thanh toán"
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `a failed payment keeps the order and can be tried again`

#### Scenario: Order lifecycle: an expired order shows the expiry message and no pay action
- **WHEN** the buyer opens the pay page of an order that is CANCELLED with `PAYMENT_EXPIRED`, and again of a PENDING order whose `payment_due_at` is in the past
- **THEN** both show "Đơn hàng đã hết hạn thanh toán", neither shows a payment button, and no payment is read or started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `expired order shows the expiry message`

#### Scenario: Order lifecycle: a COD order on the pay page offers no payment
- **WHEN** the buyer opens the pay page of a PENDING COD order
- **THEN** the page shows "Đơn hàng thanh toán khi nhận hàng" and no payment button, and no payment is started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `cod order offers no online payment`

#### Scenario: Order lifecycle: the pay page makes no call for another buyer's order
- **WHEN** the buyer opens the pay page and `GetOrder` refuses the order with 403 or 404 because the order is not the buyer's
- **THEN** the pay page renders not-found and no payment is read or started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `unreadable order makes no payment call`

#### Scenario: Order lifecycle: the pay page of a non-pending order makes no payment call
- **WHEN** the buyer opens the pay page of a PAID, a SHIPPED and a COMPLETED order, and of an order CANCELLED with `CANCEL_REASON_CHANGED_MIND` that never had a transaction
- **THEN** the first three show "Đơn hàng đã được thanh toán" with a "Xem đơn hàng" link to `/account/orders/{id}`; the cancelled one shows "Đơn hàng đã bị hủy" and the shared words of its reason for the buyer ("Tồn kho sản phẩm đã được hoàn lại cho người bán.") instead of a 404; none shows a payment button; the card shows the order's total and payment method; no payment is read or started
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `non-pending order renders its state without payment calls`

#### Scenario: Order lifecycle: a payment refused after expiry refreshes the page
- **WHEN** the buyer presses "Thanh toán" and `StartPayment` fails because the order expired meanwhile
- **THEN** a message in place shows and `router.refresh()` is called once so the server renders the expiry state
- **VERIFIED BY**: `apps/buyer/src/features/payment/PayButton.test.tsx` `refreshes the page after any other failure, so that an expired order shows`

#### Scenario: Order lifecycle: a failed payment does not claim the order was cancelled
- **WHEN** the pay page is rendered for a PENDING online order with a FAILED transaction before its deadline
- **THEN** the page does not contain "đơn hàng đã bị hủy" nor "hoàn tác"
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `no false cancellation claim`

#### Scenario: Order lifecycle: an expired order detail names the expiry
- **WHEN** the buyer order detail is rendered for a CANCELLED order with `cancel_reason = PAYMENT_EXPIRED`, and for one with `CANCEL_REASON_CHANGED_MIND`
- **THEN** the first shows "Đơn hàng đã hết hạn thanh toán và được hệ thống hủy tự động." and the second shows the existing "Tồn kho sản phẩm đã được hoàn lại cho người bán."
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `expired cancel names the expiry`

#### Scenario: Order lifecycle: a failed payment can be retried from the order list
- **WHEN** a buyer places a MOCK_MOMO order, fails the payment, opens the order list, presses "Thanh toán lại" and pays successfully
- **THEN** the pay page offers "Thanh toán", and after a successful payment at the mock provider the order shows "Đã thanh toán" and `GetOrder` returns status PAID
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/order_lifecycle_ui.feature` `Order lifecycle: a failed payment can be retried from the order list`

#### Scenario: Order lifecycle: the pay page opens for an order that has no transaction
- **WHEN** a buyer's online order exists with no payment transaction and the buyer opens its pay page
- **THEN** the page returns 200 with the amount and "Thanh toán"
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `an order without a transaction can be paid`

#### Scenario: Order lifecycle: an unpaid order expires and the pay page says so
- **WHEN** the stack runs with the short payment deadline of the lifecycle overlay and a buyer's online order stays unpaid past its deadline
- **THEN** within the sweep interval the order list shows "Đã hủy", its pay page shows "Đơn hàng đã hết hạn thanh toán" with no payment buttons, and `GetOrder` returns `cancel_reason = CANCEL_REASON_PAYMENT_EXPIRED`
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `expired order shows the expiry message`; `apps/buyer/src/features/order/OrderList.test.tsx` `a cancelled order shows Đã hủy and no pay link`; `contexts/ordering/order/internal/order/lifecycle_test.go` `TestExpiryCancelsUnpaidOrderAndReleasesStock`
