## MODIFIED Requirements

### Requirement: The buyer confirms receipt of a shipped order

A SHIPPED order with a delivery time SHALL offer "Đã nhận được hàng" on the buyer detail and list, also while its return request is PENDING or APPROVED. Confirming SHALL call `ConfirmReceipt`, then show the order COMPLETED with the review buttons. IF the server answers `ORDER_NOT_DELIVERED` THEN the UI SHALL say that the order has not reached the buyer yet; IF the order is no longer SHIPPED THEN the UI SHALL show "Đơn hàng đã được hoàn thành." in the dialog and read the order again when the dialog is left. A refused confirmation SHALL NOT read the order again while its message is shown. A SHIPPED order with `auto_complete_at` SHALL state the automatic completion time.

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
- **THEN** it returns the error "Đơn hàng đã được hoàn thành." and does not revalidate
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `confirm after auto-complete is explained`

#### Scenario: Order lifecycle: a confirm before delivery is explained

- **WHEN** `confirmReceiptAction` gets `ORDER_NOT_DELIVERED`
- **THEN** it returns "Đơn hàng chưa được giao đến bạn. Hãy thử lại sau khi nhận được hàng." and does not revalidate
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

#### Scenario: Order lifecycle: a refusal stays readable until the dialog is left
- **WHEN** a confirmation is refused and the order would no longer offer "Đã nhận được hàng"
- **THEN** the message stays in the dialog, and the order is read again only when the dialog is left
- **VERIFIED BY**: `apps/buyer/src/features/order/ConfirmReceiptButton.test.tsx` `keeps a refusal readable and reads the order again only when the dialog is left`
