## MODIFIED Requirements

### Requirement: Order status changes follow one transition table with actor classes

`team-order` SHALL accept a status change only if it is in this table, made by an allowed actor class:

| From | To | Actor |
|---|---|---|
| `Pending` | `Paid` | system: the payment-settlement consumer only |
| `Pending` | `Shipped` | seller (`CreateShipment` or `UpdateOrderStatus`), and only when `payment_method` is COD (`PAYMENT_METHOD_COD`, or the legacy value 0) |
| `Paid` | `Shipped` | seller (`CreateShipment` or `UpdateOrderStatus`) |
| `Shipped` | `Completed` | seller |
| `Pending`, `Paid` | `Cancelled` | buyer (`CancelOrder`); admin (`ForceFailSaga`) |
| `Pending` | `Cancelled` | system: the lifecycle sweep, unpaid-order expiry only (reason `PAYMENT_EXPIRED`) |

`Completed` and `Cancelled` SHALL be terminal. An admin SHALL act with the seller's class on `UpdateOrderStatus`. A caller who
is not the order's buyer, seller or an admin SHALL get `PERMISSION_DENIED` before any status is revealed; a target the
caller's class may never request through that RPC (for example `Paid` or `Cancelled`) SHALL get
`PERMISSION_DENIED`; a target the class may request but not from the current status SHALL get `FAILED_PRECONDITION`. A
rejected change SHALL leave the order unchanged. The `Pending` to `Shipped` COD rule SHALL be part of the compare-and-set
write itself and SHALL be the same guard for `CreateShipment` and `UpdateOrderStatus`, so a non-COD `Pending` order is never
`Shipped` by any caller or race and gets `FAILED_PRECONDITION` from both. `UpdateOrderStatus` to `Shipped` SHALL write the
`OrderShipped` outbox row and create the shipment, with its first checkpoint and the optional tracking number as its
`tracking_code`, in the same transaction as the status change. That request names no carrier, so the shipment's carrier
SHALL be empty and its checkpoint SHALL name none; `CreateShipment` without a carrier SHALL use the default `SPX`.
Orders already `Shipped` without a shipment SHALL NOT be backfilled.

#### Scenario: A completed order cannot be reopened

- **WHEN** the seller calls `UpdateOrderStatus` to `Pending` on their `Completed` order
- **THEN** the call fails and the order read through the gateway is still `Completed`
- **VERIFIED BY**: team-order `internal/rpc` `TestUpdateOrderStatusPendingTargetRefused`

#### Scenario: A seller cannot mark an order paid

- **WHEN** the seller calls `UpdateOrderStatus` to `Paid` on their `Pending` order
- **THEN** the call fails with `permission_denied` and the order is still `Pending`
- **VERIFIED BY**: team-order `internal/rpc` `TestUpdateOrderStatusPaidTargetRefused`

#### Scenario: Skipping from paid straight to completed is refused

- **WHEN** the seller calls `UpdateOrderStatus` to `Completed` on their `Paid` order
- **THEN** the call fails with `failed_precondition` and the order is still `Paid`
- **VERIFIED BY**: team-order `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

#### Scenario: A stranger cannot change an order's status

- **WHEN** a buyer who is neither the order's buyer nor its seller calls `UpdateOrderStatus` on it
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: team-order `internal/rpc` `TestUpdateOrderStatusRefusedWritesNoAudit`

#### Scenario: Order expiry: System may cancel only from Pending
- **WHEN** the transition table is asked for the source statuses from which the system actor may reach `Cancelled`
- **THEN** it returns exactly `Pending`, and the buyer actor's set stays `Pending` and `Paid`
- **VERIFIED BY**: team-order `internal/order` `TestAllowedFromCancelledSystemIsPendingOnly`

#### Scenario: Order expiry: A seller or admin cannot request Cancelled through UpdateOrderStatus
- **WHEN** the seller calls `UpdateOrderStatus` to `Cancelled` on their `Pending` order
- **THEN** the call fails with `permission_denied` and the order is still `Pending`
- **VERIFIED BY**: team-order `internal/order` `TestUpdateOrderStatusCancelledStillForbidden`

#### Scenario: The seller ships a paid order

- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Paid` order
- **THEN** the order is `Shipped`, exactly one `OrderShipped` outbox row exists for it and `GetShipmentTracking` finds its shipment by the given tracking number
- **VERIFIED BY**: team-order `internal/order` `TestUpdateOrderStatusShippedStoresTheGivenTrackingCode`

#### Scenario: Fulfilment: UpdateOrderStatus ships a COD order from Pending
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Pending` COD order
- **THEN** the order is `Shipped`, one `OrderShipped` outbox row exists for it and one shipment without a carrier exists for it
- **VERIFIED BY**: team-order `internal/order` `TestUpdateOrderStatusShipsCODFromPending`

#### Scenario: Fulfilment: UpdateOrderStatus cannot ship an unpaid online-pay order
- **WHEN** the seller or an admin calls `UpdateOrderStatus` to `Shipped` on a `Pending` order with an online payment method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no `OrderShipped` row exists
- **VERIFIED BY**: team-order `internal/order` `TestUpdateOrderStatusShippedPendingOnlineRefused`

#### Scenario: Fulfilment: A shipment is refused for an order already shipped through UpdateOrderStatus
- **WHEN** the seller calls `CreateShipment` for an order already `Shipped` through `UpdateOrderStatus`
- **THEN** the call fails with `failed_precondition`, the first shipment is unchanged and the order has exactly one `OrderShipped` outbox row
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipmentAfterUpdateOrderStatusShippedRefused`

#### Scenario: Fulfilment: A COD order is shipped from Pending
- **WHEN** the seller calls `CreateShipment` for their `Pending` order whose payment method is COD
- **THEN** the order is `Shipped` and one shipment exists for it
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipment_CODPendingOrderShips`

#### Scenario: Fulfilment: A legacy order with payment method 0 counts as COD
- **WHEN** the seller calls `CreateShipment` for a `Pending` order whose stored payment method is 0
- **THEN** the order is `Shipped` and one shipment exists for it
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipment_PaidOrderShips`

#### Scenario: Fulfilment: An unpaid online-pay order cannot be shipped
- **WHEN** the seller calls `CreateShipment` for a `Pending` order whose payment method is an online method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no shipment exists for it
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipment_PendingOnlineOrderRefused`

#### Scenario: Fulfilment: The COD rule is decided inside the compare-and-set write
- **WHEN** `UpdateOrderStatusFrom` is asked to move a `Pending` order with an online payment method to `Shipped` from `Pending`
- **THEN** it returns `ErrStatusConflict` and the stored row is unchanged
- **VERIFIED BY**: team-order `internal/store` `TestUpdateOrderStatusFrom_PendingToShippedRequiresCOD_Postgres`

### Requirement: Shipment creation moves the order through the table

`CreateShipment` SHALL, in ONE store transaction, move the order to `Shipped` with the compare-and-set write (from `Paid`,
or from `Pending` only when the order is cash-on-delivery), insert the shipment and its checkpoints, and write the
`OrderShipped` outbox row. The shipment SHALL be created only if the status write won. For an order in any other status, or
a `Pending` order that is not cash-on-delivery, it SHALL fail with `FAILED_PRECONDITION`, create no shipment and leave the
order unchanged. A failure of the shipment insert (for example a duplicate `tracking_code`) or of the outbox write SHALL roll
the status change back. It SHALL NOT discard a failed status write.
`tracking_code` is optional for `CreateShipment` and `UpdateOrderStatus`: when it is empty the shipment and the order SHALL
store none and SHALL never carry an invented number. A present `tracking_code` SHALL be unique across shipments; a
duplicate SHALL fail with `ALREADY_EXISTS` from both RPCs and leave the order unshipped.

#### Scenario: Shipping a cancelled order is refused

- **WHEN** the seller calls `CreateShipment` for an order the buyer has cancelled
- **THEN** the call fails with `failed_precondition`, no shipment exists for the order, and the order is still `Cancelled`
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `CreateShipment` for their `Paid` order
- **THEN** the order is `Shipped`, `tracking_code` is returned, and `GetShipmentTracking` by order id returns the shipment with one checkpoint
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipment_PaidOrderShips`

#### Scenario: Fulfilment: CreateShipment without a carrier uses the default
- **WHEN** the seller calls `CreateShipment` without a carrier for their `Paid` order
- **THEN** the shipment's carrier is `SPX` and its first checkpoint names it
- **VERIFIED BY**: team-order `internal/order` `TestCreateShipmentWithoutACarrierUsesTheDefault`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a buyer who is not the order's seller and not an admin calls `CreateShipment`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: team-order `internal/rpc` `TestCreateShipmentStrangerDenied`

#### Scenario: Fulfilment: Shipping without a tracking code stores none
- **WHEN** the seller ships two `Paid` orders without a tracking code, one through `CreateShipment` and one through `UpdateOrderStatus`
- **THEN** both orders are `Shipped`, each has a shipment, and no shipment or order has a tracking code
- **VERIFIED BY**: team-order `internal/order` `TestShippingWithoutATrackingCodeNeverInventsOne`

#### Scenario: Fulfilment: The tracking code is optional in the database
- **WHEN** migration 0032 runs on a database with one shipment
- **THEN** shipments without a tracking code can be stored, a second shipment with an existing code is rejected, and no shipment was added for a shipped order
- **VERIFIED BY**: team-order `migrations` `TestShipmentTrackingCodeOptionalMigrationUpAndDown`
