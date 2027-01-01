## MODIFIED Requirements

### Requirement: Lifecycle notifications open real pages

The notification shown to a seller for a new order SHALL be in the inbox of the seller app and open `/seller/orders/{id}` of the seller's own order there, and the pay reminder shown to a buyer SHALL open `/checkout/pay/{id}` on that buyer's own unpaid order. The notifications page of the buyer app SHALL ask for the notices of the audience BUYER only and SHALL render every `link_url` unchanged; the inbox of the seller app SHALL render only a path that starts with `/chat` as an absolute link to the buyer app.

#### Scenario: Order lifecycle: the new-order notification opens the seller order
- **WHEN** a buyer places an order and the seller opens "Thông báo" in the seller app and follows "Đơn hàng mới"
- **THEN** the seller lands on `/seller/orders/{id}` of the seller app showing that order with status 200
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `opens the order of a notice in the seller app`; `apps/seller/src/app/seller/orders/[id]/page.route.test.tsx` `renders the order named by the route id`; `apps/seller/src/app/notificationLinks.contract.test.ts` `the notification link %s opens the page %s`; `contexts/messaging/notification/internal/events/order_test.go` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order lifecycle: another seller cannot open the new-order link
- **WHEN** a different seller opens `/seller/orders/{id}` of an order that is not theirs, taken from the first seller's notification
- **THEN** the response is the not-found page (404) and shows no order data
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_GetOrder_Authz`

#### Scenario: Order lifecycle: the payment reminder opens the pay page
- **WHEN** the stack runs with the short reminder lead of the lifecycle overlay and a buyer's online order nears its deadline
- **THEN** the buyer's notifications page shows one payment reminder whose link opens `/checkout/pay/{id}` with the payment simulator visible
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestPaymentReminderNotifiesBuyer`

#### Scenario: A link that only looks like a seller path stays on the buyer app
- **WHEN** a notification's `link_url` is `/sellers/x`, `/checkout/pay/{id}` or empty
- **THEN** the item links to `/sellers/x`, `/checkout/pay/{id}` or `#` respectively, never to the seller app
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `renders the link of a notice unchanged`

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
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a shipped order offers receipt and return only after delivery`; `apps/buyer/src/features/order/OrderList.test.tsx` `a row offers receipt only after delivery`; `apps/buyer/src/features/order/domain/lifecycle.test.ts` `no receipt before delivery`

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

## REMOVED Requirements

### Requirement: Returns follow the return window

**Reason**: It lets the page decide from status, window and refunds whether a return can be asked for.

**Migration**: `undo-screens` "A return is offered when the server allows it", with the texts about the window and the order that is not delivered; the rules themselves are in `undo-stages` "The allowed actions are the rules of the writes".
