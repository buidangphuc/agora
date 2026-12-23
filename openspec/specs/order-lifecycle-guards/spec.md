# order-lifecycle-guards Specification

## Purpose
Defines which order status changes are legal and who may make them, how `order` enforces them atomically under
concurrency on every write path, what a cancel does to stock and vouchers, and how late payment events are handled.

## Requirements

### Requirement: Order status changes follow one transition table with actor classes

`order` SHALL accept a status change only if it is in this table, made by an allowed actor class:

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
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusPendingTargetRefused`

#### Scenario: A seller cannot mark an order paid

- **WHEN** the seller calls `UpdateOrderStatus` to `Paid` on their `Pending` order
- **THEN** the call fails with `permission_denied` and the order is still `Pending`
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusPaidTargetRefused`

#### Scenario: Skipping from paid straight to completed is refused

- **WHEN** the seller calls `UpdateOrderStatus` to `Completed` on their `Paid` order
- **THEN** the call fails with `failed_precondition` and the order is still `Paid`
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

#### Scenario: A stranger cannot change an order's status

- **WHEN** a buyer who is neither the order's buyer nor its seller calls `UpdateOrderStatus` on it
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusRefusedWritesNoAudit`

#### Scenario: Order expiry: System may cancel only from Pending
- **WHEN** the transition table is asked for the source statuses from which the system actor may reach `Cancelled`
- **THEN** it returns exactly `Pending`, and the buyer actor's set stays `Pending` and `Paid`
- **VERIFIED BY**: `order` `internal/order` `TestAllowedFromCancelledSystemIsPendingOnly`

#### Scenario: Order expiry: A seller or admin cannot request Cancelled through UpdateOrderStatus
- **WHEN** the seller calls `UpdateOrderStatus` to `Cancelled` on their `Pending` order
- **THEN** the call fails with `permission_denied` and the order is still `Pending`
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusCancelledStillForbidden`

#### Scenario: The seller ships a paid order

- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Paid` order
- **THEN** the order is `Shipped`, exactly one `OrderShipped` outbox row exists for it and `GetShipmentTracking` finds its shipment by the given tracking number
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShippedStoresTheGivenTrackingCode`

#### Scenario: Fulfilment: UpdateOrderStatus ships a COD order from Pending
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Pending` COD order
- **THEN** the order is `Shipped`, one `OrderShipped` outbox row exists for it and one shipment without a carrier exists for it
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShipsCODFromPending`

#### Scenario: Fulfilment: UpdateOrderStatus cannot ship an unpaid online-pay order
- **WHEN** the seller or an admin calls `UpdateOrderStatus` to `Shipped` on a `Pending` order with an online payment method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no `OrderShipped` row exists
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShippedPendingOnlineRefused`

#### Scenario: Fulfilment: A shipment is refused for an order already shipped through UpdateOrderStatus
- **WHEN** the seller calls `CreateShipment` for an order already `Shipped` through `UpdateOrderStatus`
- **THEN** the call fails with `failed_precondition`, the first shipment is unchanged and the order has exactly one `OrderShipped` outbox row
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipmentAfterUpdateOrderStatusShippedRefused`

#### Scenario: Fulfilment: A COD order is shipped from Pending
- **WHEN** the seller calls `CreateShipment` for their `Pending` order whose payment method is COD
- **THEN** the order is `Shipped` and one shipment exists for it
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CODPendingOrderShips`

#### Scenario: Fulfilment: A legacy order with payment method 0 counts as COD
- **WHEN** the seller calls `CreateShipment` for a `Pending` order whose stored payment method is 0
- **THEN** the order is `Shipped` and one shipment exists for it
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_PaidOrderShips`

#### Scenario: Fulfilment: An unpaid online-pay order cannot be shipped
- **WHEN** the seller calls `CreateShipment` for a `Pending` order whose payment method is an online method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no shipment exists for it
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_PendingOnlineOrderRefused`

#### Scenario: Fulfilment: The COD rule is decided inside the compare-and-set write
- **WHEN** `UpdateOrderStatusFrom` is asked to move a `Pending` order with an online payment method to `Shipped` from `Pending`
- **THEN** it returns `ErrStatusConflict` and the stored row is unchanged
- **VERIFIED BY**: `order` `internal/store` `TestUpdateOrderStatusFrom_PendingToShippedRequiresCOD_Postgres`

### Requirement: Status changes are compare-and-set

Every status write (`UpdateOrderStatus`, `CancelOrder`, `ForceFailSaga`, `CreateShipment` and the payment consumer)
SHALL apply only if the order is still in one of the statuses the transition allows at the moment of the write, decided
by the write itself and not by an earlier read. Of two racing conflicting writes exactly one SHALL succeed and the other
SHALL fail with `FAILED_PRECONDITION` (or, for the consumer, be ignored). Writes that already emit an outbox event with
the transition (`Paid`, `Shipped`) SHALL keep doing so in the same transaction, and `UpdateOrderStatus` to `Shipped` SHALL now emit `OrderShipped` too. For `CreateShipment` that transaction
SHALL also contain the shipment row and its checkpoints, so the status write, the shipment and the `OrderShipped` row
commit together or not at all. The database SHALL reject any `orders.status` outside `Pending..Cancelled`
(`orders_status_check`).

#### Scenario: Concurrent cancels restore stock once

- **WHEN** a buyer sends two `CancelOrder` calls for the same `Pending` order (quantity 2, listing stock 8) at the same time
- **THEN** exactly one succeeds, the other fails with `failed_precondition`, and the listing's stock is 10
- **VERIFIED BY**: e2e `features/order/oic_lifecycle_guards.feature` "Concurrent cancels restore stock once"

#### Scenario: A cancel racing a shipment applies exactly one of them

- **WHEN** the seller ships a `Paid` order while its buyer cancels it at the same time
- **THEN** exactly one call succeeds; the order is `Shipped` with stock unchanged, or `Cancelled` with its stock restored once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/status_cas_test.go` `TestUpdateOrderStatusFrom_Postgres`

#### Scenario: Fulfilment: A duplicate tracking code leaves the order unshipped
- **WHEN** the seller calls `CreateShipment` with a `tracking_code` that already belongs to another shipment, for their `Paid` order
- **THEN** the call fails, the order is still `Paid`, no shipment row and no `OrderShipped` outbox row exists for it, and a retry with a fresh code ships it
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_DuplicateTrackingCodeLeavesOrderUnshipped_Postgres`

#### Scenario: Fulfilment: Status, shipment, checkpoints and outbox row commit together
- **WHEN** the seller ships a `Paid` order
- **THEN** the order status `Shipped`, one shipment row, its first checkpoint and one `OrderShipped` outbox row are all visible after the same single transaction, and when the outbox write is forced to fail none of the four is present
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_OutboxSameTransaction_Postgres`

#### Scenario: Fulfilment: A losing status write creates no shipment
- **WHEN** the buyer's cancel wins the compare-and-set while the seller's `CreateShipment` runs for the same order
- **THEN** the seller's call fails with `failed_precondition` and no shipment row exists
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

### Requirement: Cancelling claims the order first, then returns its stock and voucher hold

A cancel SHALL first move the order to `Cancelled` with the compare-and-set write; only the caller that wins SHALL release
the order's own reservations by their original reservation ids and then release the voucher hold placed for the order
(`ReleaseReservation` on `<order id>`, and on `platform:<checkout id>` under the rule of the platform voucher requirement).
The unpaid-order expiry sweep SHALL use the same path. A release that fails SHALL be recorded durably and retried by the
`order` sweep until it succeeds; the sweep SHALL also release reservations still held by a `Cancelled` order (a crash
between claim and release). A voucher release failure SHALL be logged, SHALL NOT fail the cancel, and SHALL be retried by the lifecycle sweep until it succeeds (see "Voucher settlement is durable"). A cancel of an order
that is not `Pending` or `Paid` SHALL fail with `FAILED_PRECONDITION` and release nothing.

#### Scenario: Cancelling a paid order restores its stock once

- **WHEN** a buyer cancels their `Paid` order for quantity 2 of a listing with stock 8
- **THEN** the order is `Cancelled` and the listing's stock is 10
- **VERIFIED BY**: e2e `features/order/oic_lifecycle_guards.feature` "Cancelling a paid order restores its stock once"

#### Scenario: Cancelling a shipped order is refused and keeps its stock

- **WHEN** a buyer cancels their `Shipped` order
- **THEN** the call fails with `failed_precondition`, the order is still `Shipped` and the listing's stock is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_ShippedOrderIsRefusedAndReleasesNothing`

#### Scenario: A cancel whose stock release fails is retried until the stock returns

- **WHEN** a buyer cancels a `Pending` order for quantity 2 of a listing with stock 8 while `listing` is stopped, and
  `listing` is then started again
- **THEN** the cancel succeeds with the order `Cancelled`, and within the configured reservation TTL plus two sweep
  intervals the listing's stock is 10, and stays 10
- **VERIFIED BY**: e2e `features/order/oic_lifecycle_guards.feature` "A cancel whose stock release fails is retried until the stock returns"

#### Scenario: Fulfilment: Cancelling an order releases its bound voucher hold
- **WHEN** a buyer cancels a `Pending` order whose shop voucher hold was bound to it at placement
- **THEN** `ReleaseReservation` is called once with the order id and the order is `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderReleasesBoundVoucherHold`

#### Scenario: Fulfilment: A failing voucher release does not fail the cancel
- **WHEN** `ReleaseReservation` fails with a transport error while the buyer cancels a `Pending` order that holds a voucher
- **THEN** the cancel succeeds with the order `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelPlatformReleaseErrorNeverFailsCancel`

### Requirement: Only a still-pending order is marked paid by settlement

The `PaymentSettled` consumer SHALL move an order to `Paid` only from `Pending`, in the compare-and-set write that also
records `paid_at`. A settled event for an order in any other status SHALL be acknowledged without changing the order and
logged with the order id and its current status; this includes an order already `Shipped` as cash-on-delivery. The
consumer SHALL commit the order's voucher hold only for an order that reached `Paid` (`paid_at` set), so a cancelled
or shipped order's voucher is never redeemed by a late payment. Redelivery SHALL remain a no-op. A payment attempted after
the order is `Cancelled` SHALL be refused by `payment` (see `unpaid-order-payment`), so it never reaches this consumer.

#### Scenario: A late payment after cancel is ignored

- **WHEN** a buyer starts an online payment for a `Pending` order, cancels the order, and then pays it
- **THEN** the payment call fails with `failed_precondition`, the order read through the gateway stays `Cancelled` and
  its listing's stock is restored once
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumer_LateSuccessAfterCancelIsIgnored`

#### Scenario: Payment racing cancel ends cancelled with stock restored once

- **WHEN** a buyer's online payment succeeds while the buyer cancels the same `Pending` order at the same time
- **THEN** the order ends `Cancelled` and its listing's stock is restored once
- **VERIFIED BY**: e2e `features/order/oic_lifecycle_guards.feature` "Payment racing cancel ends cancelled with stock restored once"

#### Scenario: A late payment of a cancelled voucher order leaves the voucher unused

- **WHEN** a buyer checks out with a voucher whose quota is 1, cancels the order, and then pays it
- **THEN** the payment call fails with `failed_precondition`, the order stays `Cancelled` and another buyer can still
  check out with that voucher
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumer_LateSuccessAfterCancelIsIgnored`

#### Scenario: Fulfilment: A late settlement on a shipped order is acknowledged without change
- **WHEN** a `PaymentSettled` event arrives for a COD order that is already `Shipped` and holds a shop voucher
- **THEN** the order stays `Shipped` with no `paid_at`, no `CommitReservation` call is made and the event is acknowledged
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumer_ShippedOrderAcknowledgedWithoutChange`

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
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `CreateShipment` for their `Paid` order
- **THEN** the order is `Shipped`, `tracking_code` is returned, and `GetShipmentTracking` by order id returns the shipment with one checkpoint
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_PaidOrderShips`

#### Scenario: Fulfilment: CreateShipment without a carrier uses the default
- **WHEN** the seller calls `CreateShipment` without a carrier for their `Paid` order
- **THEN** the shipment's carrier is `SPX` and its first checkpoint names it
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipmentWithoutACarrierUsesTheDefault`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a buyer who is not the order's seller and not an admin calls `CreateShipment`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentStrangerDenied`

#### Scenario: Fulfilment: Shipping without a tracking code stores none
- **WHEN** the seller ships two `Paid` orders without a tracking code, one through `CreateShipment` and one through `UpdateOrderStatus`
- **THEN** both orders are `Shipped`, each has a shipment, and no shipment or order has a tracking code
- **VERIFIED BY**: `order` `internal/order` `TestShippingWithoutATrackingCodeNeverInventsOne`

#### Scenario: Fulfilment: The tracking code is optional in the database
- **WHEN** shipments with and without a tracking code are stored for an order
- **THEN** several shipments without a tracking code are accepted and a second shipment with an existing code is rejected
- **VERIFIED BY**: `order` `internal/store` `TestShipmentTrackingCodeIsOptionalAndUnique`

### Requirement: A cash-on-delivery order's vouchers are committed when it completes

When a cash-on-delivery order (`payment_method` COD or the legacy value 0) moves to `Completed`, by the seller through
`UpdateOrderStatus`, by the buyer through `ConfirmReceipt` or by the system through `AutoCompleteShipped`, `order` SHALL,
after the winning compare-and-set write, call `CommitReservation` for `<order id>` when the order has a `voucher_code` and
for `platform:<checkout id>` when it has a `platform_voucher_code` and a `checkout_id`. A call that loses the
compare-and-set SHALL commit nothing. A commit failure SHALL be logged, SHALL NOT undo or fail the completion, and SHALL be retried by the lifecycle sweep (see "Voucher settlement is durable"). An online
order SHALL NOT be committed here (it commits on `PaymentSettled`). A COD order that is `Cancelled` SHALL NOT be committed.

#### Scenario: Fulfilment: The buyer confirming a COD order commits its voucher
- **WHEN** the buyer calls `ConfirmReceipt` for a `Shipped` COD order that holds a shop voucher and a platform voucher
- **THEN** the order is `Completed` and `CommitReservation` is called once with the order id and once with `platform:<checkout id>`
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptCommitsCODVouchers`

#### Scenario: Fulfilment: The seller completing a COD order commits its voucher
- **WHEN** the seller calls `UpdateOrderStatus` to `Completed` on a `Shipped` COD order that holds a shop voucher
- **THEN** `CommitReservation` is called once with the order id
- **VERIFIED BY**: `order` `internal/order` `TestSellerCompletionCommitsCODVoucher`

#### Scenario: Fulfilment: The auto-complete sweep commits a COD order's voucher
- **WHEN** `AutoCompleteShipped` completes a `Shipped` COD order that holds a shop voucher
- **THEN** `CommitReservation` is called once with the order id, and a second sweep makes no commit call
- **VERIFIED BY**: `order` `internal/order` `TestAutoCompleteCommitsCODVoucherOnce`

#### Scenario: Fulfilment: An online order completing commits nothing
- **WHEN** the buyer calls `ConfirmReceipt` for a `Shipped` online-pay order that holds a shop voucher
- **THEN** the order is `Completed` and no `CommitReservation` call is made
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptOnlineOrderCommitsNothing`

#### Scenario: Fulfilment: A losing completion commits nothing
- **WHEN** the buyer and the system race to complete the same COD order and one loses the compare-and-set
- **THEN** `CommitReservation` is called once in total for the shop voucher
- **VERIFIED BY**: `order` `internal/order` `TestConcurrentCODCompletionCommitsOnce`

#### Scenario: Fulfilment: A commit failure does not undo the completion
- **WHEN** `CommitReservation` fails with a transport error while the buyer confirms a COD order
- **THEN** the call succeeds with the order `Completed`
- **VERIFIED BY**: `order` `internal/order` `TestCODCommitFailureDoesNotFailCompletion`

### Requirement: Voucher settlement is durable

When an order that holds a shop or platform voucher reaches `Paid`, reaches `Completed` as cash-on-delivery, or reaches `Cancelled` unpaid, the same transaction as the status change SHALL record on the order that its voucher holds are not yet settled and whether a commit or a release is owed (column `orders.voucher_settle_state`: 0 none, 1 commit owed, 2 release owed, written by the same SQL statement as the status change in `UpdateOrderStatusFrom`, the only status write, which the consumer, cancel, expiry, auto-complete and confirm paths all use). The order service SHALL still attempt the call inline (`CommitReservation` for `<order id>` and `platform:<checkout id>`, or `ReleaseReservation` under the platform-release rule) right after the change. The lifecycle sweep SHALL retry every order whose state is not 0, at most 100 per tick, until the call succeeds, then clear the state with a compare-and-set that does not clear a state changed meanwhile. A `FAILED_PRECONDITION` answer (hold already released, expired or committed the other way) SHALL be treated as settled and logged. A failed inline call SHALL NOT fail or undo the status change. An order cancelled after it was paid SHALL keep its owed commit. The `PaymentSettled` consumer keeps committing inline and still returns its error for redelivery.

#### Scenario: Fulfilment: A failed inline commit of a completed COD order is settled by the sweep
- **WHEN** `CommitReservation` fails with a transport error while the buyer confirms a COD order with a shop voucher, and the next lifecycle sweep runs with promotion healthy
- **THEN** the order was `Completed` at once, `voucher_settle_state` was 1 after the confirm, the sweep calls `CommitReservation` with the order id, and the state is 0 afterwards
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesCODCommitAfterInlineFailure`

#### Scenario: Fulfilment: A failed inline commit of a paid online order is settled by the sweep
- **WHEN** the `PaymentSettled` consumer marks an order `Paid` and `CommitReservation` fails, and the sweep runs with promotion healthy
- **THEN** the sweep commits the hold and clears the state
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesOnlinePaidCommitAfterInlineFailure`

#### Scenario: Fulfilment: A failed inline release of a cancelled order is settled by the sweep
- **WHEN** `ReleaseReservation` fails while the buyer cancels an unpaid order, and the sweep runs with promotion healthy
- **THEN** the sweep calls `ReleaseReservation` with the order id and the state is 0 afterwards; an expired unpaid order is settled the same way
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesCancelReleaseAfterInlineFailure`

#### Scenario: Fulfilment: The sweep keeps retrying while promotion is down
- **WHEN** promotion keeps failing across three sweep ticks
- **THEN** the state stays non-zero each tick, no tick fails or panics, and the first tick with promotion healthy settles it
- **VERIFIED BY**: `order` `internal/order` `TestSweepRetriesVoucherSettlementUntilSuccess`

#### Scenario: Fulfilment: A refused settlement call is treated as settled
- **WHEN** the sweep calls `ReleaseReservation` and promotion answers `FAILED_PRECONDITION` because the hold was already committed
- **THEN** the state is cleared and a warning is logged naming the order id
- **VERIFIED BY**: `order` `internal/order` `TestSweepTreatsRefusedCommitAsSettled`

#### Scenario: Fulfilment: An order without a voucher is never marked
- **WHEN** an order with no `voucher_code` and no `platform_voucher_code` is paid, completed or cancelled
- **THEN** its `voucher_settle_state` stays 0 and the sweep makes no promotion call for it
- **VERIFIED BY**: `order` `internal/store` `TestVoucherSettleMarkIgnoresOrdersWithoutVoucher_Postgres`

#### Scenario: Fulfilment: A paid order that is later cancelled keeps its owed commit
- **WHEN** a paid online order whose commit is still owed is cancelled
- **THEN** `voucher_settle_state` stays 1 and no release is owed
- **VERIFIED BY**: `order` `internal/store` `TestVoucherSettleMarkPaidThenCancelledKeepsCommit_Postgres`
