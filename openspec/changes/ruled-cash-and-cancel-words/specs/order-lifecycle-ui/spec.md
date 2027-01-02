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
- **THEN** `cancelOrder` is called once with id "o1", the label of `wrong_item` and `CancelReason.WRONG_ITEM`, and the buyer list and detail paths are revalidated
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code`

#### Scenario: Order lifecycle: an unknown cancel reason is refused before any call
- **WHEN** `cancelOrderAction` receives "payment_expired", "admin_force_fail" or any value outside the five options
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

#### Scenario: Order lifecycle: a wrong address has its own reason
- **WHEN** the buyer picks "Tôi nhập sai địa chỉ nhận hàng" and confirms
- **THEN** `cancelOrder` is called with `CancelReason.WRONG_ADDRESS`, and the choice for a changed mind does not name the address
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code for`

## ADDED Requirements

### Requirement: The server accepts a wrong address as a reason of the buyer

`CancelOrder` SHALL accept `CANCEL_REASON_WRONG_ADDRESS` from the buyer of the order and store it like the other reasons of a buyer.

#### Scenario: A buyer cancels for a wrong address
- **WHEN** the buyer cancels a pending order with `CANCEL_REASON_WRONG_ADDRESS`
- **THEN** the order and its `OrderCancelled` fact carry that reason
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresAWrongAddress`

#### Scenario: A wrong address from somebody else is not stored
- **WHEN** a user who is not the buyer of the order cancels it with a reason of the buyer
- **THEN** the call is refused with `PERMISSION_DENIED` and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderOtherUserWithReasonDenied`
