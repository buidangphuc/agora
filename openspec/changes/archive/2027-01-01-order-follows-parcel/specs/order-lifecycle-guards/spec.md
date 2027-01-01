## ADDED Requirements

### Requirement: A delivery that fails ends the order

`order` SHALL cancel a `Shipped` order whose parcel failed, through the one cancel path, for the reasons `PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED` and `PICKUP_FAILED` only, with the actor `DELIVERY` in the undo. The request SHALL name the tracking code of the order. The compare-and-set SHALL refuse it when the code differs, when the order is delivered or when the order is not `Shipped`. An open return claim of a cancelled order SHALL be closed in the same transaction, before the undo is decided.

#### Scenario: Order follows parcel: Three failed attempts end a cash order and bring the stock back

- **WHEN** the parcel of a shipped cash order with xu, a voucher and a flash unit comes back
- **THEN** the order is `Cancelled`, one undo of the actor DELIVERY moves no money and is borne by the seller, the xu, the voucher, the flash unit and the stock come back and no `OrderCompleted` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestARefusedCashParcelEndsTheOrder`; `e2e/tests/e2e/features/order/order_follows_parcel.feature` `Order follows parcel: Three failed attempts end a cash order and bring the stock back`

#### Scenario: Order follows parcel: A returned paid parcel gives the rest back

- **WHEN** the parcel of a paid order comes back, with and without an earlier goodwill refund
- **THEN** all undos of the order add up to what was paid
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestAReturnedPaidParcelGivesTheRestBack`

#### Scenario: Order follows parcel: A parcel ends only its own order

- **WHEN** a parcel names a wrong or an empty code, another reason, an unknown order or a delivered one
- **THEN** nothing is cancelled
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestAParcelEndsOnlyItsOwnOrder`

### Requirement: Lost goods are written off and paid by Agora

A cancel for `PARCEL_LOST` or `PARCEL_DAMAGED` SHALL be borne by Agora and SHALL write the reservations of the order off instead of releasing their stock. No other cancel SHALL be borne by Agora. Both reasons SHALL be accepted only from `Shipped`.

#### Scenario: Order follows parcel: Lost goods are written off

- **WHEN** the parcel of a paid order is lost or damaged and the sweeps run
- **THEN** the reservations are written off, no stock is released and the one undo is borne by Agora
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestALostParcelIsWrittenOff`

#### Scenario: Order follows parcel: Only a shipped order is borne by Agora

- **WHEN** a `Pending` or a `Paid` order is ended as lost
- **THEN** the call is refused and no undo is written
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestOnlyAShippedOrderIsBorneByAgora`

### Requirement: A cash-on-delivery order's vouchers are committed on receipt or by the sweep

When a cash-on-delivery order (`payment_method` COD or the legacy value 0) moves to `Completed`, by the buyer through `ConfirmReceipt` or by the system through `AutoCompleteShipped`, `order` SHALL,
after the winning compare-and-set write, call `CommitReservation` for `<order id>` when the order has a `voucher_code` and
for `platform:<checkout id>` when it has a `platform_voucher_code` and a `checkout_id`. A call that loses the
compare-and-set SHALL commit nothing. A commit failure SHALL be logged, SHALL NOT undo or fail the completion, and SHALL be retried by the lifecycle sweep (see "Every voucher call that an order owes is made"). An online
order SHALL NOT be committed here (it commits on `PaymentSettled`). A COD order that is `Cancelled` SHALL NOT be committed.

#### Scenario: Fulfilment: The buyer confirming a COD order commits its voucher
- **WHEN** the buyer calls `ConfirmReceipt` for a `Shipped` COD order that holds a shop voucher and a platform voucher
- **THEN** the order is `Completed` and `CommitReservation` is called once with the order id and once with `platform:<checkout id>`
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptCommitsCODVouchers`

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

## MODIFIED Requirements

### Requirement: Order status changes follow one transition table with actor classes

`order` SHALL accept a status change only if it is in this table, made by an allowed actor class:

| From | To | Actor |
|---|---|---|
| `Pending` | `Paid` | system: the payment-settlement consumer only |
| `Pending` | `Shipped` | seller (`CreateShipment` or `UpdateOrderStatus`), and only when `payment_method` is COD (`PAYMENT_METHOD_COD`, or the legacy value 0) |
| `Paid` | `Shipped` | seller (`CreateShipment` or `UpdateOrderStatus`) |
| `Shipped` | `Completed` | buyer (`ConfirmReceipt`); system (auto-complete sweep); only once the order is delivered |
| `Shipped` | `Cancelled` | delivery: the parcel failed, only while the order is not delivered; staff (`ForceFailSaga`): only a hand-over older than 14 days without a delivery |
| `Pending`, `Paid` | `Cancelled` | buyer (`CancelOrder`); staff (`ForceFailSaga`) |
| `Pending` | `Cancelled` | system: the lifecycle sweep, unpaid-order expiry only (reason `PAYMENT_EXPIRED`) |
| `Pending`, `Paid` | `Cancelled` | enforcement: the lifecycle sweep, only for a banned seller (reason `CANCEL_REASON_SELLER_UNAVAILABLE`) |

`Completed` and `Cancelled` SHALL be terminal. An admin SHALL act with the seller's class on `UpdateOrderStatus`. Neither
the seller nor an admin SHALL complete an order: asking for `Completed` SHALL get `PERMISSION_DENIED`. A caller who
is not the order's buyer, seller or an admin SHALL get `PERMISSION_DENIED` before any status is revealed; a target the
caller's class may never request through that RPC (for example `Paid` or `Cancelled`) SHALL get
`PERMISSION_DENIED`; a target the class may request but not from the current status SHALL get `FAILED_PRECONDITION`. A
rejected change SHALL leave the order unchanged. The `Pending` to `Shipped` COD rule SHALL be part of the compare-and-set
write itself and SHALL be the same guard for `CreateShipment` and `UpdateOrderStatus`, so a non-COD `Pending` order is never
`Shipped` by any caller or race and gets `FAILED_PRECONDITION` from both. `UpdateOrderStatus` to `Shipped` SHALL write the
`OrderShipped` outbox row and create the shipment in the same transaction as the status change.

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
- **THEN** the call fails with `permission_denied` and the order is still `Paid`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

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
- **THEN** the order is `Shipped` with the parcel code that `order` made, exactly one `OrderShipped` outbox row exists for it and a later `CreateShipment` is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestEveryHandOverMakesOneCode`; `contexts/ordering/order/internal/order` `TestCreateShipmentAfterUpdateOrderStatusShippedRefused`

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

#### Scenario: Seller ban: Only the enforcement actor lets the system cancel a paid order
- **WHEN** the transition table is asked for every actor, and a payment expiry reaches a `Paid` order
- **THEN** the enforcement actor may cancel from `Pending` and `Paid` and move nothing else
- **AND** the payment expiry is refused and the order is still `Paid`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/transitions_test.go` `TestAllowedFrom_MatchesTheTableForEveryPair`, `contexts/ordering/order/internal/order/banned_seller_test.go` `TestPaymentExpiryNeverCancelsAPaidOrder`

#### Scenario: Order follows parcel: A seller cannot complete an order

- **WHEN** the seller of a delivered `Shipped` order calls `UpdateOrderStatus` to `Completed`
- **THEN** the call fails with `permission_denied` and the order is still `Shipped`
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestSellerAndStaffCannotComplete`; `e2e/tests/e2e/features/order/order_follows_parcel.feature` `Order follows parcel: A seller cannot complete an order`

### Requirement: Cancelling claims the order first, then returns its stock and voucher hold

A cancel SHALL first move the order to `Cancelled` with the compare-and-set write; only the caller that wins SHALL release
the order's own reservations by their original reservation ids and then release the voucher hold placed for the order
(`ReleaseReservation` on `<order id>`, and on `platform:<checkout id>` under the rule of the platform voucher requirement).
The unpaid-order expiry sweep, a failed delivery and a force cancel SHALL use the same path; the stock of lost or damaged goods is the one exception (see "Lost goods are written off and paid by Agora"). A release that fails SHALL be recorded durably and retried by the
`order` sweep until it succeeds; the sweep SHALL also release reservations still held by a `Cancelled` order (a crash
between claim and release). A voucher SHALL be released however the order was paid. A voucher release failure SHALL be logged, SHALL NOT fail the cancel, and SHALL be retried by the lifecycle sweep until it succeeds (see "Every voucher call that an order owes is made"). A buyer's cancel of an order
that is not `Pending` or `Paid` SHALL fail with `FAILED_PRECONDITION` and release nothing.

#### Scenario: Cancelling a paid order restores its stock once

- **WHEN** a buyer cancels their `Paid` order for quantity 2 of a listing with stock 8
- **THEN** the order is `Cancelled` and the listing's stock is 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_PaidOrderRestoresStock`; `contexts/catalog/listing/internal/store/pg_stock_events_test.go` `TestPG_StockEvents_RealChangesOnly`

#### Scenario: Cancelling a shipped order is refused and keeps its stock

- **WHEN** a buyer cancels their `Shipped` order
- **THEN** the call fails with `failed_precondition`, the order is still `Shipped` and the listing's stock is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_ShippedOrderIsRefusedAndReleasesNothing`

#### Scenario: A cancel whose stock release fails is retried until the stock returns

- **WHEN** a buyer cancels a `Pending` order for quantity 2 of a listing with stock 8 while `listing` is stopped, and
  `listing` is then started again
- **THEN** the cancel succeeds with the order `Cancelled`, and within the configured reservation TTL plus two sweep
  intervals the listing's stock is 10, and stays 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_FailingReleaseIsParkedAndSwept`; `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_HangingReleaseIsBoundedAndParked`; `contexts/ordering/order/internal/order/compensation_retry_test.go` `TestCompensationReleaseParksAfterThreeFailures`; `contexts/ordering/order/internal/app/sweep_test.go` `TestReservationSweepRetriesAfterFailure`

#### Scenario: Fulfilment: Cancelling an order releases its bound voucher hold
- **WHEN** a buyer cancels a `Pending` order whose shop voucher hold was bound to it at placement
- **THEN** `ReleaseReservation` is called once with the order id and the order is `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderReleasesBoundVoucherHold`

#### Scenario: Fulfilment: A failing voucher release does not fail the cancel
- **WHEN** `ReleaseReservation` fails with a transport error while the buyer cancels a `Pending` order that holds a voucher
- **THEN** the cancel succeeds with the order `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelPlatformReleaseErrorNeverFailsCancel`

#### Scenario: Fulfilment: Cancelling a paid order gives its used voucher back
- **WHEN** a buyer cancels a `Paid` order whose shop voucher was committed, and another whose commit is still owed
- **THEN** `ReleaseReservation` is called once for each with the order id, no commit follows, and nothing is owed afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_voucher_test.go` `TestCancellingAPaidOrderReleasesItsUsedVoucher`

## REMOVED Requirements

### Requirement: A cash-on-delivery order's vouchers are committed when it completes

**Reason**: The seller no longer completes an order.

**Migration**: Replaced by "A cash-on-delivery order's vouchers are committed on receipt or by the sweep".
