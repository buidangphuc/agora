# order-read-access Specification

## Purpose
Requires `order`'s saga view and its force-fail helper to describe what actually happened to an order, built from
persisted order, reservation and payment facts instead of a simulated story.

## Requirements

### Requirement: The saga view reflects persisted state

`GetSagaState` SHALL build its steps from the order's persisted status, its reservation records and its `paid_at`, and
SHALL NOT report a step as succeeded unless it happened. Step statuses SHALL be `SUCCESS`, `PENDING`, `SKIPPED` or
`COMPENSATED`: order created and stock reserved are `SUCCESS`; payment is `PENDING` while the order is `Pending`,
`SUCCESS` once it reached `Paid` (with the `paid_at` time when recorded), and `SKIPPED` for an order cancelled before
payment; confirmation (non-cancelled orders) is `PENDING` while `Pending`, else `SUCCESS`; compensation (cancelled orders)
is `COMPENSATED` with `is_compensated` true only when every reservation of the order is released or written off, and
`PENDING` while any release awaits retry. With a written-off reservation the step SHALL NOT say that stock came back.
The payment of a delivered cash-on-delivery order is `SUCCESS` without a time. A step whose time is not recorded SHALL carry no timestamp. The compensation reason SHALL be the
neutral "order cancelled". Access stays buyer-or-admin.

#### Scenario: A pending order's saga view shows payment pending

- **WHEN** the buyer reads the saga view of their `Pending` order
- **THEN** the created and reserved steps are `SUCCESS`, the payment and confirmation steps are `PENDING`, and
  `is_compensated` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PendingOrder`

#### Scenario: A paid order's saga view shows the payment time

- **WHEN** the buyer reads the saga view of an order whose online payment succeeded
- **THEN** the payment step is `SUCCESS` with a timestamp and no compensation is reported
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PaidOrderShowsPaymentTime`

#### Scenario: A cancelled order with released stock shows completed compensation

- **WHEN** the buyer reads the saga view of their `Pending` order after cancelling it
- **THEN** the payment step is `SKIPPED`, the compensation step is `COMPENSATED`, and `is_compensated` is true
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_CancelledAllReleased`

#### Scenario: A cancelled order awaiting a stock release shows compensation pending

- **WHEN** the buyer reads the saga view of an order cancelled while `listing` was stopped, before it is started again
- **THEN** the compensation step is `PENDING` and `is_compensated` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_CancelledWithParkedRelease`

#### Scenario: A lost parcel ends the compensation without stock coming back
- **WHEN** the saga view of a cancelled order with a written-off reservation is read
- **THEN** compensation is `COMPENSATED` and its detail says that no stock was returned
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sagaview_test.go` `TestSagaViewShowsOnlyRecordedFacts`

#### Scenario: A delivered cash order shows the money as collected
- **WHEN** the saga view of a delivered, not completed cash-on-delivery order is read
- **THEN** payment is `SUCCESS` without a time
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sagaview_test.go` `TestSagaViewShowsOnlyRecordedFacts`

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

### Requirement: Admin overrides on order RPCs require order.admin

Wherever an order RPC lets staff act on an order that is not theirs, `order` SHALL recognise them by the permission of
the call only: `order.view` for `GetOrder` and `GetSagaState`, `order.edit` for `UpdateOrderStatus` and
`CreateShipment`, `return.view` and `return.decide` for the return-request RPCs. The scopes `admin` and `order.admin`
SHALL NOT open an order. The order's own buyer or seller keeps their access, and a SERVICE principal
holding `order.read` keeps `GetOrder`.

#### Scenario: An admin token without order.admin cannot read another user's saga

- **WHEN** a caller whose token carries `admin` and `order.admin` but not `order.view` calls `GetSagaState` on a buyer's order
- **THEN** the call fails with `permission_denied`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestBareAdminDoesNotOpenOrders`

#### Scenario: The admin can still read another user's saga

- **WHEN** the seeded admin calls `GetSagaState` on a buyer's order
- **THEN** the call succeeds and returns that order's saga view
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestBareAdminDoesNotOpenOrders`

#### Scenario: A buyer cannot force-fail another buyer's order

- **WHEN** buyer B calls `ForceFailSaga` on buyer A's `Pending` order
- **THEN** the gateway answers 403 and A's order is still `Pending`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_admin_scope_test.go` `TestForceFailSaga_NeedsAdminAndOrderAdmin`

### Requirement: Shipment tracking is readable only by the order's parties

`OrderService.GetShipmentTracking` SHALL fail `InvalidArgument` when none of `tracking_code`, `order_id` and `shipment_id` is set, SHALL require a principal (`Unauthenticated` for none or an anonymous one), SHALL resolve the shipment by tracking code, shipment id or order id as before, SHALL load the shipment's order and SHALL return the shipment only when `canViewOrder` holds for the principal (the order's buyer, its seller, a user with the staff permission `order.view`, or a service with scope `order.read`); any other caller SHALL get `PermissionDenied` and no shipment data. An unknown shipment SHALL be `NotFound` for an authenticated caller.

#### Scenario: The buyer and the seller read the tracking of their order
- **GIVEN** an order of buyer B and seller S with a shipment and two checkpoints
- **WHEN** B calls `GetShipmentTracking` by `order_id`, and S calls it by `tracking_code`
- **THEN** both receive the shipment with its two checkpoints
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingBuyerAndSellerAllowed`

#### Scenario: A service with order.read and an admin may read it
- **WHEN** a service principal with scope `order.read`, and a member of staff with `order.view`, call `GetShipmentTracking` by `shipment_id`
- **THEN** both receive the shipment
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingServiceAndAdminAllowed`

#### Scenario: A stranger gets nothing by any lookup key
- **GIVEN** an order of buyer B with a shipment
- **WHEN** user X, who is neither its buyer nor its seller, calls `GetShipmentTracking` by `order_id`, by `shipment_id` and by `tracking_code`
- **THEN** each call fails `PermissionDenied` and the response carries no carrier, location or description
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingStrangerPermissionDenied`

#### Scenario: A service without order.read is denied
- **WHEN** a service principal with no `order.read` scope calls `GetShipmentTracking`
- **THEN** the call fails `PermissionDenied`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingServiceWithoutScopeDenied`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** a caller with no principal, and a caller with principal id `anonymous`, call `GetShipmentTracking` with a valid tracking code
- **THEN** both fail `Unauthenticated`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingAnonymousUnauthenticated`

#### Scenario: An empty request or an unknown shipment is rejected
- **WHEN** an authenticated user calls `GetShipmentTracking` with no key, and then with an unknown `tracking_code`
- **THEN** the first fails `InvalidArgument` and the second `NotFound`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetShipmentTrackingInvalidAndUnknown`
