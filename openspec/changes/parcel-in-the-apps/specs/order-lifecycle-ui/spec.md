## MODIFIED Requirements

### Requirement: Cancel is offered only where the backend allows it and sends a reason code

The buyer order detail SHALL offer "Hủy đơn" only for PENDING and PAID orders; a SHIPPED order SHALL offer "Yêu cầu trả hàng" and "Đã nhận được hàng" instead, and only once its parcel is delivered, and COMPLETED and CANCELLED orders SHALL offer no cancel. The cancel dialog SHALL send the label and a `CancelReason` code chosen from a fixed table (`changed_mind`, `wrong_item`, `damaged`, `delivery_delay`); the UI SHALL NOT be able to send `CANCEL_REASON_PAYMENT_EXPIRED` or `CANCEL_REASON_ADMIN_FORCE_FAIL`.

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
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a shipped order offers receipt and return only after delivery`; `apps/buyer/src/features/order/OrderList.test.tsx` `a row offers receipt only after delivery`; `apps/buyer/src/features/order/domain/lifecycle.test.ts` `no return and no receipt before delivery`

#### Scenario: Order lifecycle: cancel sends the reason code with the label
- **WHEN** `cancelOrderAction("o1", "wrong_item")` runs
- **THEN** `cancelOrder` is called once with id "o1", the label of `wrong_item` and `CancelReason.WRONG_ITEM`, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code`

#### Scenario: Order lifecycle: an unknown cancel reason is refused before any call
- **WHEN** `cancelOrderAction` receives "payment_expired", "admin_force_fail" or any value outside the four options
- **THEN** it returns `{ ok: false, error: "Lý do hủy không hợp lệ." }` and `cancelOrder` is never called
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `unknown cancel reason is refused`

#### Scenario: Order lifecycle: a refused cancel keeps the dialog open with the server error
- **WHEN** the buyer confirms a cancel and the server answers `FAILED_PRECONDITION`
- **THEN** an error toast shows the error text of the action, the dialog stays open and "Xác nhận hủy đơn" is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `a refused cancel keeps the dialog open`

#### Scenario: Order lifecycle: cancelling an order that is not the buyer's is refused
- **WHEN** a buyer submits `cancelOrderAction` for another buyer's order and the server answers `PERMISSION_DENIED`
- **THEN** the action returns `{ ok: false }` with the generic message and revalidates nothing
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel of a foreign order is refused`

#### Scenario: Order lifecycle: the buyer cancels a paid order with a reason
- **WHEN** a buyer cancels a PAID order choosing "Sản phẩm bị lỗi / hư hỏng" in the dialog
- **THEN** the detail shows "Đã hủy" and `GetOrder` returns `cancel_reason = CANCEL_REASON_DAMAGED`
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `the dialog sends the chosen option value, not the label (Order lifecycle: cancel sends the reason code with the label)`; `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code (Order lifecycle: cancel sends the reason code with the label)`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `cancel calls cancelOrderAction once and the badge follows the revalidated order`; `apps/buyer/src/lib/gateway/orders.test.ts` `Order lifecycle: cancel sends the reason code with the label`; `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_PaidOrderRestoresStock`; `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresChosenReason`

### Requirement: The buyer confirms receipt of a shipped order

A SHIPPED order with a delivery time SHALL offer "Đã nhận được hàng" on the buyer detail and list, also while its return request is PENDING or APPROVED. Confirming SHALL call `ConfirmReceipt`, then show the order COMPLETED with the review buttons. IF the server answers `ORDER_NOT_DELIVERED` THEN the UI SHALL say that the order has not reached the buyer yet; IF the order is no longer SHIPPED THEN the UI SHALL show "Đơn hàng đã được hoàn thành." and refresh. A SHIPPED order with `auto_complete_at` SHALL state the automatic completion time.

#### Scenario: Order lifecycle: a shipped order row offers receipt on the buyer list
- **WHEN** the buyer order list is rendered with one delivered SHIPPED, one PAID and one COMPLETED order
- **THEN** only the SHIPPED row contains "Đã nhận được hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `shipped row offers receipt`

#### Scenario: Order lifecycle: a shipped order with an open return still offers receipt
- **WHEN** the buyer order detail is rendered for a SHIPPED order whose return request is PENDING, and for one whose return is APPROVED
- **THEN** both contain "Đã nhận được hàng" (the server allows `ConfirmReceipt` while a return is PENDING or APPROVED)
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `receipt offered while a return is open`

#### Scenario: Order lifecycle: confirming receipt calls the server and completes the order
- **WHEN** the buyer opens "Đã nhận được hàng" on a SHIPPED order and confirms in the dialog
- **THEN** `confirmReceipt` is called once with the order id, a success toast "Đã xác nhận nhận hàng." shows, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/ConfirmReceiptButton.test.tsx` `confirm calls ConfirmReceipt and revalidates`

#### Scenario: Order lifecycle: leaving the dialog sends nothing
- **WHEN** the buyer opens the receipt dialog and presses "Chưa" or closes it
- **THEN** `confirmReceipt` is not called and the order status is unchanged
- **VERIFIED BY**: `apps/buyer/src/features/order/ConfirmReceiptButton.test.tsx` `cancelling the dialog sends nothing`

#### Scenario: Order lifecycle: a confirm that lost to auto-complete is explained
- **WHEN** `confirmReceiptAction` gets `FAILED_PRECONDITION` from the server
- **THEN** it returns the error "Đơn hàng đã được hoàn thành." and revalidates the buyer list and detail paths
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `confirm after auto-complete is explained`

#### Scenario: Order lifecycle: a confirm before delivery is explained

- **WHEN** `confirmReceiptAction` gets `ORDER_NOT_DELIVERED`
- **THEN** it returns "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng." and revalidates the buyer list and detail paths
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `a confirm before delivery is not read as completed`

#### Scenario: Order lifecycle: a refused confirm shows the server error
- **WHEN** `confirmReceiptAction` gets `PERMISSION_DENIED` or any other error
- **THEN** it returns `{ ok: false }` with the generic message and does not revalidate
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `refused confirm returns the server error`

#### Scenario: Order lifecycle: only the buyer view offers the receipt button
- **WHEN** the seller (not the buyer, a 403 case on the server) opens the seller order detail of a SHIPPED order
- **THEN** it does not contain "Đã nhận được hàng"
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `seller view has no receipt button`

#### Scenario: Order lifecycle: a shipped order states its automatic completion time
- **WHEN** the detail is rendered for a SHIPPED order with `auto_complete_at` set, and for one without it
- **THEN** the first contains "Tự động hoàn thành vào" with that date and the second contains no such text
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `shipped shows the auto-complete time when set`

#### Scenario: Order lifecycle: the buyer confirms receipt and the review prompt opens
- **WHEN** the seller ships a paid order and the buyer opens its detail and confirms "Đã nhận được hàng"
- **THEN** the detail shows "Đã hoàn thành" and an "Đánh giá" button, and `GetOrder` returns status COMPLETED with `completed_at` set
- **VERIFIED BY**: `apps/buyer/src/features/order/ConfirmReceiptButton.test.tsx` `Order lifecycle: confirming receipt calls the server and completes the order - confirm calls ConfirmReceipt and revalidates`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a completed order reads Đã hoàn thành`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers a return and review, but no cancel, on a completed order`; `apps/buyer/src/lib/gateway/orders.test.ts` `Order lifecycle: confirming receipt calls the server and completes the order`; `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptBuyerConfirmsShippedOrder`

#### Scenario: Order lifecycle: the system completes a shipped order when the buyer does not
- **WHEN** the stack runs with the short auto-complete time of the lifecycle overlay and a shipped order is left alone
- **THEN** within the sweep interval after that time the buyer detail shows "Đã hoàn thành" with an "Đánh giá" button and no "Đã nhận được hàng"
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepLifecycleCompletesAShippedOrderPastItsDeadline`

### Requirement: Returns follow the return window

The buyer SHALL be offered "Yêu cầu trả hàng" for a delivered SHIPPED order and for a delivered COMPLETED order while `now < return_window_ends_at`, SHALL NOT be offered it before delivery, and SHALL NOT be offered it for a PAID order or from the instant `return_window_ends_at` is reached. A COMPLETED order with a window SHALL show "Có thể trả hàng đến <date>" while a return is offered and "Đã hết thời hạn trả hàng" only once the window has ended. A goodwill refund, of a cash order or of an order paid online, SHALL NOT take the offer away: the form starts at and allows no more than the order value less the order's `direct_refunded_amount`, with no offer when nothing is left. A cash order also lists a return row of kind `REFUND_ONLY` for it, and the offer is made again below those rows. A server refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `order` SHALL be shown as a fixed Vietnamese message.

#### Scenario: Order lifecycle: a return is offered for shipped orders and inside the window
- **WHEN** `canReturn` is evaluated for a delivered SHIPPED order and for a delivered COMPLETED order whose `return_window_ends_at` is one day after now
- **THEN** it is true for both and the detail shows "Yêu cầu trả hàng" and, for the completed one, "Có thể trả hàng đến"
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `return offered when shipped or inside the window`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`

#### Scenario: Order lifecycle: a return is not offered on a paid order
- **WHEN** `canReturn` is evaluated for PAID, PENDING and CANCELLED orders
- **THEN** it is false for all three
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `no return before shipping`

#### Scenario: Order lifecycle: the return window closes at its end instant
- **WHEN** `canReturn` is evaluated for a COMPLETED order at 1 ms before `return_window_ends_at` and at exactly `return_window_ends_at`
- **THEN** it is true then false, and the detail at the second instant shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `return window closes at its end instant`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`

#### Scenario: Order lifecycle: a completed order without a window leaves the decision to the server
- **WHEN** `canReturn` is evaluated for a delivered COMPLETED order with no `return_window_ends_at`
- **THEN** it is true and no "Có thể trả hàng đến" text is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/domain/lifecycle.test.ts` `completed order without window is offered`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`

#### Scenario: Order lifecycle: a completed order that is not delivered is not called closed

- **WHEN** the detail is rendered for a COMPLETED order without a delivery time whose `return_window_ends_at` is after now
- **THEN** it shows neither "Yêu cầu trả hàng", "Có thể trả hàng đến" nor "Đã hết thời hạn trả hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `no closed text while the window is open`

#### Scenario: Order lifecycle: a window-closed refusal is explained
- **WHEN** `createReturnRequestAction` gets a refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `order`
- **THEN** it returns the error "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành)." for `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN` and `REFUND_AMOUNT_INVALID` their own fixed Vietnamese texts, and for any other refusal the generic message
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `window closed refusal is explained`

#### Scenario: Order lifecycle: a return on an order that is not the buyer's is refused
- **WHEN** `createReturnRequestAction` for an order that is not the owner's gets `PERMISSION_DENIED` (403) from the server
- **THEN** it returns `{ ok: false }` with the generic message and the returns list is not revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `foreign order return is refused`

#### Scenario: Order lifecycle: a return is accepted on a shipped order
- **WHEN** a buyer opens the detail of a SHIPPED order and submits a return with a reason
- **THEN** the modal closes and the returns tab shows a "Chờ duyệt" badge, and `ListOrderReturns` returns one PENDING return
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order lifecycle: after the return window no return is offered
- **WHEN** the stack runs with the short return window of the lifecycle overlay and a buyer opens a completed order after that window
- **THEN** the detail shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng", and a `CreateReturnRequest` for it through the gateway is refused with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestWindowClosedIsFailedPrecondition`

#### Scenario: Order lifecycle: a goodwill refund keeps the return request
- **WHEN** orders of 50000 inside their window have 20000 or 50000 given back as goodwill refunds, on a cash order with a return row and on an order paid online without one
- **THEN** after 20000 "Yêu cầu trả hàng" is offered for 30000 in the header and in the returns tab, and after 50000 nothing is offered
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `still offers a return for what a goodwill refund left`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `offers no return when a goodwill refund left nothing`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `offers a return below goodwill refunds, limited to what is left`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `limits an online order to what a goodwill refund left without a row`; `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `offers no return on an online order given back in full`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `limits an online order to what a goodwill refund left without a row`; `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `offers no return on an online order given back in full`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers no return on a shipped order given back in full`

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
- **THEN** an error toast shows and `router.refresh()` is called once so the server renders the expiry state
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
