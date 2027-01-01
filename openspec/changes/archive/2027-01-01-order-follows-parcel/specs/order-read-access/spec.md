## MODIFIED Requirements

### Requirement: ForceFailSaga validates its step and reports what it did

`ForceFailSaga` SHALL be callable only by a principal of type user holding the staff permission `order.force_cancel`; any
other caller (including an owner, a buyer, a SERVICE principal, and a token with `admin` and `order.admin` only) SHALL
get `PERMISSION_DENIED` and the order SHALL be unchanged. Buyers cancel through `CancelOrder`. `ForceFailSaga` SHALL accept
`fail_step` empty, `payment` or `shipping` and reject any other value with `INVALID_ARGUMENT`, leaving the order
unchanged. It SHALL cancel through the normal cancel path (claim, stock release, voucher release) and answer
`success=true` only when the order's reservations were all released; when the order was cancelled but a release is
parked for retry it SHALL answer `success=false` with a message saying the release is pending retry. The returned saga
view SHALL be the persisted one. A `Shipped` order SHALL be cancelled only when it is not delivered and was handed over more than 14 days ago. An order that cannot be cancelled SHALL fail with `FAILED_PRECONDITION`.

#### Scenario: An unknown fail_step is rejected

- **WHEN** the admin calls `ForceFailSaga` with `fail_step` "banana" on a buyer's `Pending` order
- **THEN** the call fails with `invalid_argument` and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestForceFailSaga_UnknownStepRejectedBeforeAnyWrite`

#### Scenario: A clean force-fail reports success

- **WHEN** the admin calls `ForceFailSaga` with `fail_step` "payment" on a buyer's `Pending` order for quantity 2 of a
  listing with stock 8
- **THEN** `success` is true, the order is `Cancelled`, the returned saga view is compensated, and the stock is 10
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestForceFailSaga_CleanFailReportsSuccess`

#### Scenario: A force-fail with a parked release reports failure

- **WHEN** the admin calls `ForceFailSaga` on a buyer's `Pending` order while `listing` is stopped
- **THEN** `success` is false, the message says the stock release is pending retry, and the order is `Cancelled`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestForceFailSaga_ParkedReleaseReportsFailure`

#### Scenario: Force-failing a shipped order is refused

- **WHEN** the admin calls `ForceFailSaga` on a buyer's `Shipped` order handed over less than 14 days ago, or delivered
- **THEN** the call fails with `failed_precondition` and the order is still `Shipped`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestForceFailSaga_ShippedOrderRefused`

#### Scenario: An admin token without order.admin cannot force-fail

- **WHEN** a caller whose token carries `admin` and `order.admin` but not `order.force_cancel` calls `ForceFailSaga` on a buyer's
  `Pending` order
- **THEN** the call fails with `permission_denied` and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestForceFailSaga_NeedsAdminAndOrderAdmin`

#### Scenario: Order follows parcel: Staff cancel a hand-over that hangs

- **WHEN** staff force cancel an order that was handed over 15 days ago without a delivery
- **THEN** the audit row is written first and the order is `Cancelled` by the actor STAFF with its stock back
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc` `TestStaffCancelAnOrderThatHangs`
