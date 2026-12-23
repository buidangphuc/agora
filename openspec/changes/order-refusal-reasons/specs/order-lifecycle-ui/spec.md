## MODIFIED Requirements

### Requirement: Cancel is offered only where the backend allows it and sends a reason code

The buyer order detail SHALL offer "Hủy đơn" only for PENDING and PAID orders; a SHIPPED order SHALL offer "Yêu cầu trả hàng" and "Đã nhận được hàng" instead, and COMPLETED and CANCELLED orders SHALL offer no cancel. The cancel dialog SHALL send the label and a `CancelReason` code chosen from a fixed table (`changed_mind`, `wrong_item`, `damaged`, `delivery_delay`); the UI SHALL NOT be able to send `CANCEL_REASON_PAYMENT_EXPIRED` or `CANCEL_REASON_ADMIN_FORCE_FAIL`.

#### Scenario: Order lifecycle: cancel is offered only for pending and paid orders
- **WHEN** the buyer order detail is rendered for orders in PENDING, PAID, SHIPPED, COMPLETED and CANCELLED
- **THEN** "Hủy đơn" is present for exactly PENDING and PAID and absent for the other three
- **VERIFIED BY**: `team-frontend/src/features/order/OrderDetailView.test.tsx` `cancel only for pending and paid`

#### Scenario: Order lifecycle: a shipped order offers receipt and return instead of cancel
- **WHEN** the buyer order detail is rendered for a SHIPPED order
- **THEN** "Hủy đơn" is absent and "Yêu cầu trả hàng" and "Đã nhận được hàng" are present
- **VERIFIED BY**: `team-frontend/src/features/order/OrderDetailView.test.tsx` `shipped offers receipt and return`

#### Scenario: Order lifecycle: cancel sends the reason code with the label
- **WHEN** `cancelOrderAction("o1", "wrong_item")` runs
- **THEN** `cancelOrder` is called once with id "o1", the label of `wrong_item` and `CancelReason.WRONG_ITEM`, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `cancel sends the reason code`

#### Scenario: Order lifecycle: an unknown cancel reason is refused before any call
- **WHEN** `cancelOrderAction` receives "payment_expired", "admin_force_fail" or any value outside the four options
- **THEN** it returns `{ ok: false, error: "Lý do hủy không hợp lệ." }` and `cancelOrder` is never called
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `unknown cancel reason is refused`

#### Scenario: Order lifecycle: a refused cancel keeps the dialog open with the server error
- **WHEN** the buyer confirms a cancel and the server answers `FAILED_PRECONDITION`
- **THEN** an error toast shows the error text of the action, the dialog stays open and "Xác nhận hủy đơn" is enabled again
- **VERIFIED BY**: `team-frontend/src/features/order/OrderActionButtons.test.tsx` `a refused cancel keeps the dialog open`

#### Scenario: Order lifecycle: cancelling an order that is not the buyer's is refused
- **WHEN** a buyer submits `cancelOrderAction` for another buyer's order and the server answers `PERMISSION_DENIED`
- **THEN** the action returns `{ ok: false }` with the generic message and revalidates nothing
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `cancel of a foreign order is refused`

#### Scenario: Order lifecycle: the buyer cancels a paid order with a reason
- **WHEN** a buyer cancels a PAID order choosing "Sản phẩm bị lỗi / hư hỏng" in the dialog
- **THEN** the detail shows "Đã hủy" and `GetOrder` returns `cancel_reason = CANCEL_REASON_DAMAGED`
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/order_lifecycle_ui.feature` `Order lifecycle: the buyer cancels a paid order with a reason`

### Requirement: The buyer confirms receipt of a shipped order

A SHIPPED order SHALL offer "Đã nhận được hàng" on the buyer detail and list, also while its return request is PENDING or APPROVED. Confirming SHALL call `ConfirmReceipt`, then show the order COMPLETED with the review buttons. IF the order is no longer SHIPPED THEN the UI SHALL show "Đơn hàng đã được hoàn thành." and refresh. A SHIPPED order with `auto_complete_at` SHALL state the automatic completion time.

#### Scenario: Order lifecycle: a shipped order row offers receipt on the buyer list
- **WHEN** the buyer order list is rendered with one SHIPPED, one PAID and one COMPLETED order
- **THEN** only the SHIPPED row contains "Đã nhận được hàng"
- **VERIFIED BY**: `team-frontend/src/features/order/OrderList.test.tsx` `shipped row offers receipt`

#### Scenario: Order lifecycle: a shipped order with an open return still offers receipt
- **WHEN** the buyer order detail is rendered for a SHIPPED order whose return request is PENDING, and for one whose return is APPROVED
- **THEN** both contain "Đã nhận được hàng" (the server allows `ConfirmReceipt` while a return is PENDING or APPROVED)
- **VERIFIED BY**: `team-frontend/src/features/order/OrderDetailView.test.tsx` `receipt offered while a return is open`

#### Scenario: Order lifecycle: confirming receipt calls the server and completes the order
- **WHEN** the buyer opens "Đã nhận được hàng" on a SHIPPED order and confirms in the dialog
- **THEN** `confirmReceipt` is called once with the order id, a success toast "Đã xác nhận nhận hàng." shows, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `team-frontend/src/features/order/ConfirmReceiptButton.test.tsx` `confirm calls ConfirmReceipt and revalidates`

#### Scenario: Order lifecycle: leaving the dialog sends nothing
- **WHEN** the buyer opens the receipt dialog and presses "Chưa" or closes it
- **THEN** `confirmReceipt` is not called and the order status is unchanged
- **VERIFIED BY**: `team-frontend/src/features/order/ConfirmReceiptButton.test.tsx` `cancelling the dialog sends nothing`

#### Scenario: Order lifecycle: a confirm that lost to auto-complete is explained
- **WHEN** `confirmReceiptAction` gets `FAILED_PRECONDITION` from the server
- **THEN** it returns the error "Đơn hàng đã được hoàn thành." and revalidates the buyer list and detail paths
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `confirm after auto-complete is explained`

#### Scenario: Order lifecycle: a refused confirm shows the server error
- **WHEN** `confirmReceiptAction` gets `PERMISSION_DENIED` or any other error
- **THEN** it returns `{ ok: false }` with the generic message and does not revalidate
- **VERIFIED BY**: `team-frontend/src/features/order/actions.test.ts` `refused confirm returns the server error`

#### Scenario: Order lifecycle: only the buyer view offers the receipt button
- **WHEN** the seller (not the buyer, a 403 case on the server) opens the seller order detail of a SHIPPED order
- **THEN** it does not contain "Đã nhận được hàng"
- **VERIFIED BY**: `team-frontend-seller/src/app/seller/orders/[id]/page.test.tsx` `seller view has no receipt button`

#### Scenario: Order lifecycle: a shipped order states its automatic completion time
- **WHEN** the detail is rendered for a SHIPPED order with `auto_complete_at` set, and for one without it
- **THEN** the first contains "Tự động hoàn thành vào" with that date and the second contains no such text
- **VERIFIED BY**: `team-frontend/src/features/order/OrderDetailView.test.tsx` `shipped shows the auto-complete time when set`

#### Scenario: Order lifecycle: the buyer confirms receipt and the review prompt opens
- **WHEN** the seller ships a paid order and the buyer opens its detail and confirms "Đã nhận được hàng"
- **THEN** the detail shows "Đã hoàn thành" and an "Đánh giá" button, and `GetOrder` returns status COMPLETED with `completed_at` set
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/order_lifecycle_ui.feature` `Order lifecycle: the buyer confirms receipt and the review prompt opens`

#### Scenario: Order lifecycle: the system completes a shipped order when the buyer does not
- **WHEN** the stack runs with the short auto-complete time of the lifecycle overlay and a shipped order is left alone
- **THEN** within the sweep interval after that time the buyer detail shows "Đã hoàn thành" with an "Đánh giá" button and no "Đã nhận được hàng"
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepLifecycleCompletesAShippedOrderPastItsDeadline`

### Requirement: Returns follow the return window

The buyer SHALL be offered "Yêu cầu trả hàng" for a SHIPPED order and for a COMPLETED order while `now < return_window_ends_at`, and SHALL NOT be offered it for a PAID order or from the instant `return_window_ends_at` is reached. A COMPLETED order with a window SHALL show "Có thể trả hàng đến <date>" while open and "Đã hết thời hạn trả hàng" after. A server refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `team-order` SHALL be shown as a fixed Vietnamese message.

#### Scenario: Order lifecycle: a return is offered for shipped orders and inside the window
- **WHEN** `canReturn` is evaluated for a SHIPPED order and for a COMPLETED order whose `return_window_ends_at` is one day after now
- **THEN** it is true for both and the detail shows "Yêu cầu trả hàng" and, for the completed one, "Có thể trả hàng đến"
- **VERIFIED BY**: `team-frontend/src/features/order/domain/lifecycle.test.ts` `return offered when shipped or inside the window`; `team-frontend/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`

#### Scenario: Order lifecycle: a return is not offered on a paid order
- **WHEN** `canReturn` is evaluated for PAID, PENDING and CANCELLED orders
- **THEN** it is false for all three
- **VERIFIED BY**: `team-frontend/src/features/order/domain/lifecycle.test.ts` `no return before shipping`

#### Scenario: Order lifecycle: the return window closes at its end instant
- **WHEN** `canReturn` is evaluated for a COMPLETED order at 1 ms before `return_window_ends_at` and at exactly `return_window_ends_at`
- **THEN** it is true then false, and the detail at the second instant shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng"
- **VERIFIED BY**: `team-frontend/src/features/order/domain/lifecycle.test.ts` `return window closes at its end instant`; `team-frontend/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`

#### Scenario: Order lifecycle: a completed order without a window leaves the decision to the server
- **WHEN** `canReturn` is evaluated for a COMPLETED order with no `return_window_ends_at`
- **THEN** it is true and no "Có thể trả hàng đến" text is shown
- **VERIFIED BY**: `team-frontend/src/features/order/domain/lifecycle.test.ts` `completed order without window is offered`; `team-frontend/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`

#### Scenario: Order lifecycle: a window-closed refusal is explained
- **WHEN** `createReturnRequestAction` gets a refusal with `ErrorInfo.reason` `RETURN_WINDOW_CLOSED` of domain `team-order`
- **THEN** it returns the error "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành)." for `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN` and `REFUND_AMOUNT_INVALID` their own fixed Vietnamese texts, and for any other refusal the generic message
- **VERIFIED BY**: `team-frontend/src/features/order/returns.actions.test.ts` `window closed refusal is explained`

#### Scenario: Order lifecycle: a return on an order that is not the buyer's is refused
- **WHEN** `createReturnRequestAction` for an order that is not the owner's gets `PERMISSION_DENIED` (403) from the server
- **THEN** it returns `{ ok: false }` with the generic message and the returns list is not revalidated
- **VERIFIED BY**: `team-frontend/src/features/order/returns.actions.test.ts` `foreign order return is refused`

#### Scenario: Order lifecycle: a return is accepted on a shipped order
- **WHEN** a buyer opens the detail of a SHIPPED order and submits a return with a reason
- **THEN** the modal closes and the returns tab shows a "Chờ duyệt" badge, and `ListOrderReturns` returns one PENDING return
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order lifecycle: after the return window no return is offered
- **WHEN** the stack runs with the short return window of the lifecycle overlay and a buyer opens a completed order after that window
- **THEN** the detail shows "Đã hết thời hạn trả hàng" and no "Yêu cầu trả hàng", and a `CreateReturnRequest` for it through the gateway is refused with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestWindowClosedIsFailedPrecondition`
