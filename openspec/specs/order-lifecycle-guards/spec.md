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

### Requirement: Status changes are compare-and-set

Every status write (`UpdateOrderStatus`, `CancelOrder`, `ForceFailSaga`, `CreateShipment` and the payment consumer)
SHALL apply only if the order is still in one of the statuses the transition allows at the moment of the write, decided
by the write itself and not by an earlier read. Of two racing conflicting writes exactly one SHALL succeed and the other
SHALL fail with `FAILED_PRECONDITION` (or, for the consumer, be ignored). Writes that already emit an outbox event with
the transition (`Paid`, `Shipped`) SHALL keep doing so in the same transaction, and `UpdateOrderStatus` to `Shipped` SHALL now emit `OrderShipped` too. For `CreateShipment` that transaction
SHALL also contain the shipment row, without a checkpoint, so the status write, the shipment and the `OrderShipped` row
commit together or not at all. The database SHALL reject any `orders.status` outside `Pending..Cancelled`
(`orders_status_check`).

#### Scenario: Concurrent cancels restore stock once

- **WHEN** a buyer sends two `CancelOrder` calls for the same `Pending` order (quantity 2, listing stock 8) at the same time
- **THEN** exactly one succeeds, the other fails with `failed_precondition`, and the listing's stock is 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_ConcurrentCancelsReleaseOnce`; `contexts/ordering/order/internal/store/status_cas_test.go` `TestUpdateOrderStatusFrom_Postgres`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_ReleaseReservation`

#### Scenario: A cancel racing a shipment applies exactly one of them

- **WHEN** the seller ships a `Paid` order while its buyer cancels it at the same time
- **THEN** exactly one call succeeds; the order is `Shipped` with stock unchanged, or `Cancelled` with its stock restored once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/status_cas_test.go` `TestUpdateOrderStatusFrom_Postgres`

#### Scenario: Fulfilment: A duplicate tracking code leaves the order unshipped
- **WHEN** every one of the 5 parcel codes made for the `CreateShipment` of a `Paid` order is already in use
- **THEN** the call fails, the order is still `Paid` without a code and no shipment row and no `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestFiveTakenCodesGiveUp`; `contexts/ordering/order/internal/rpc/shipment_guard_test.go` `TestFiveTakenCodesAnswerInternal`

#### Scenario: Fulfilment: Status, shipment, checkpoints and outbox row commit together
- **WHEN** the seller ships a `Paid` order
- **THEN** the order status `Shipped`, one shipment row without a checkpoint and one `OrderShipped` outbox row are all visible after the same single transaction, and when the outbox write is forced to fail none of them is present
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_OutboxSameTransaction_Postgres`

#### Scenario: Fulfilment: A losing status write creates no shipment
- **WHEN** the buyer's cancel wins the compare-and-set while the seller's `CreateShipment` runs for the same order
- **THEN** the seller's call fails with `failed_precondition` and no shipment row exists
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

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
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/unpaid_cancel_test.go` `TestVoidLosingToSettleRefunds`; `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_PaidOrderRestoresStock`; `contexts/ordering/order/internal/events/payment_test.go` `TestPaymentConsumer_PaymentRacingCancelEndsCancelled`; `contexts/payment/payment/internal/payment/unpaid_cancel_test.go` `TestSettleAndCancelRaceConverges`

#### Scenario: A late payment of a cancelled voucher order leaves the voucher unused

- **WHEN** a buyer checks out with a voucher whose quota is 1, cancels the order, and then pays it
- **THEN** the payment call fails with `failed_precondition`, the order stays `Cancelled` and another buyer can still
  check out with that voucher
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumer_LateSuccessAfterCancelIsIgnored`

#### Scenario: Fulfilment: A late settlement on a shipped order is acknowledged without change
- **WHEN** a `PaymentSettled` event arrives for a COD order that is already `Shipped` and holds a shop voucher
- **THEN** the order stays `Shipped` with no `paid_at`, no `CommitReservation` call is made and the event is acknowledged
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumer_ShippedOrderAcknowledgedWithoutChange`

### Requirement: A ban ends the seller's unshipped orders

`order` SHALL consume `platform.identity.v1.UserStatusChanged` from `identity.events` with the consumer group and DLQ of the
user erasure, and SHALL store per user whether the newest status, by `changed_at`, is `BANNED`. The consumer SHALL change no
order. An event without a `user_id`, without a usable `changed_at` or with an unknown status SHALL go to the DLQ.

Every lifecycle sweep tick SHALL cancel at most 100 `Pending` or `Paid` orders of banned sellers, oldest first, whatever the
payment method, with the claim of every cancel and the reason `CANCEL_REASON_SELLER_UNAVAILABLE`. An order that another
caller moved first SHALL be skipped. The pass SHALL return the stock, and SHALL leave the voucher and flash holds to the
sweeps that settle owed releases. It SHALL stop when its context ends. An order that is `Shipped` or `Completed`, its returns,
and the orders of other sellers SHALL NOT change. `SUSPENDED`, `RESTRICTED` and `ACTIVE` SHALL cancel nothing. Lifting a ban
SHALL stop further cancels and SHALL NOT restore a cancelled order.

`payment` SHALL refund an order cancelled from `Paid` once, and SHALL refund a payment that settled just before a cancel
from `Pending`.

#### Scenario: Seller ban: A ban ends the seller's unshipped orders and no other order
- **WHEN** an admin bans seller A, who has a paid, a cash-on-delivery, an unpaid and a shipped order, while seller B has a paid order of the same checkout
- **THEN** the three unshipped orders of A are `Cancelled` with `CANCEL_REASON_SELLER_UNAVAILABLE`, the paid one is refunded once and the buyer has one notification for each
- **AND** the shipped order of A and the order of B go on, and after the ban is lifted the stock is back and a new order of A is not cancelled
- **VERIFIED BY**: `e2e/tests/e2e/features/order/banned_seller_orders.feature` `Seller ban: A ban ends the seller's unshipped orders and no other order`

#### Scenario: Seller ban: A suspended seller keeps the unshipped orders
- **WHEN** an admin suspends a seller who has a paid and a cash-on-delivery order
- **THEN** the orders are still `Paid` and `Pending` after several sweep ticks
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/enforcement_suspend_test.go` `TestSetUserStatusSuspendPublishesSuspended`; `contexts/catalog/listing/internal/events/identity_test.go` `TestUserStatusChangedSuspendedHolds`; `contexts/catalog/listing/internal/rpc/listing_test.go` `TestGetListingHeldHiddenFromNonOwner`; `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestOnlyABanIsStoredAsBanned`; `contexts/ordering/order/internal/order/banned_seller_test.go` `TestSweepKeepsTheOrdersOfASellerWhoIsNotBanned`

#### Scenario: Seller ban: Every unshipped order is cancelled whatever its payment method
- **WHEN** the sweep runs twice for a banned seller with `Paid`, unpaid online, cash-on-delivery, legacy method 0, `Shipped` and `Completed` orders
- **THEN** the first four are `Cancelled`, each with exactly one `OrderCancelled` that names the status it was cancelled from
- **AND** the stock of the cancelled orders is back, and the `Shipped` and `Completed` orders have not changed
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestSweepCancelsEveryUnshippedOrderOfABannedSeller`, `contexts/ordering/order/internal/app/wiring_test.go` `TestRunCancelsTheUnshippedOrderOfASellerBannedOnTheIdentityTopic`

#### Scenario: Seller ban: Only a ban is stored as a ban
- **WHEN** `UserStatusChanged` arrives with `BANNED`, `SUSPENDED`, `RESTRICTED` and `ACTIVE`
- **THEN** only `BANNED` is stored as banned, no order changes in the consumer, and the sweep cancels nothing for the other three
- **VERIFIED BY**: `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestOnlyABanIsStoredAsBanned`, `contexts/ordering/order/internal/order/banned_seller_test.go` `TestSweepKeepsTheOrdersOfASellerWhoIsNotBanned`

#### Scenario: Seller ban: An older or repeated status event changes nothing
- **WHEN** a ban is delivered again, and delivered again after a newer reinstatement
- **THEN** the stored status stays that of the newest `changed_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestStatusEventsOutOfOrderKeepTheNewest`, `contexts/ordering/order/internal/store/seller_enforcement_test.go` `TestOnlyTheNewestStatusOfASellerCounts`

#### Scenario: Seller ban: An unusable status event is parked
- **WHEN** a `UserStatusChanged` has no `user_id`, no `changed_at`, an unknown status or a broken payload
- **THEN** nothing is stored, the record is on `identity.events.order.dlq` and the next event is applied
- **VERIFIED BY**: `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestUnusableStatusEventsArePermanentFailures`, `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestIdentityLoopParksABrokenStatusEventAndStoresTheNext`

#### Scenario: Seller ban: A failed store of the status is retried
- **WHEN** the database refuses the write of a status event
- **THEN** the handler returns an error that is not permanent, so the record is delivered again
- **VERIFIED BY**: `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestStatusEventStoreFailureIsRetried`

#### Scenario: Seller ban: The log holds no raw user id
- **WHEN** a status event is stored and another one is refused
- **THEN** no log line contains the user id
- **VERIFIED BY**: `contexts/ordering/order/internal/events/seller_enforcement_test.go` `TestStatusEventLogsNoRawUserID`

#### Scenario: Seller ban: Orders placed or paid after the ban are cancelled until it is lifted
- **WHEN** an order of a banned seller is placed, and another one is paid, after the first sweep
- **THEN** the next tick cancels both
- **AND** after the ban is lifted a new order stays `Pending` and the cancelled orders stay `Cancelled`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestOrdersPlacedOrPaidAfterTheBanAreCancelledUntilItIsLifted`

#### Scenario: Seller ban: One tick handles one batch and replicas cancel once
- **WHEN** a banned seller has 150 unshipped orders, one tick runs, and then two replicas run at the same time
- **THEN** the first tick cancels the 100 oldest orders and the replicas cancel the other 50 together
- **AND** each order has exactly one `OrderCancelled`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestBanPassHandlesOneBatchPerTickAndReplicasCancelOnce`

#### Scenario: Seller ban: A shipment and the ban have one winner
- **WHEN** the seller ships a `Paid` order at the moment the sweep cancels it
- **THEN** a shipped order has one shipment and no `OrderCancelled`, or a cancelled order has no shipment and the seller gets an invalid-status error
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestShippingRacesTheBanWithOneWinner`

#### Scenario: Seller ban: A payment and the ban agree on the status cancelled from
- **WHEN** a `Pending` order is paid at the moment the sweep cancels it
- **THEN** the order ends `Cancelled` with exactly one `OrderCancelled`, whose `previous_status` is `PAID` only when the payment won
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestPaymentRacesTheBanAndTheFactNamesTheStatusItWasCancelledFrom`

#### Scenario: Seller ban: The pass does not wait for promotion
- **WHEN** the sweep cancels an unpaid order that holds a voucher and may hold flash units
- **THEN** the pass makes no promotion call, and the settle sweeps then release each hold once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestBanPassLeavesPromotionToTheSweeps`

#### Scenario: Seller ban: A failed stock release does not stop the pass
- **WHEN** `listing` does not answer the stock release of the first of two orders
- **THEN** both orders are `Cancelled`, and the reservation sweep returns the missing stock later
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestBanPassGoesOnAfterAFailedStockRelease`

#### Scenario: Seller ban: The pass stops with its context
- **WHEN** the service stops while the pass works on its first order
- **THEN** no further order is cancelled by this pass
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestBanPassStopsWhenItsContextEnds`

#### Scenario: Seller ban: Returns of shipped orders are not disturbed
- **WHEN** a banned seller has shipped orders with an approved and an unanswered online return and an approved cash-on-delivery return, and their deadlines pass
- **THEN** both online returns read `REFUND_DECIDED` with one `UndoDecided` each, and the refund of the cash return can still be decided
- **AND** no shipped order is cancelled
- **VERIFIED BY**: `contexts/ordering/order/internal/order/banned_seller_test.go` `TestABanDoesNotDisturbReturnsOfShippedOrders`

#### Scenario: Seller ban: A paid order is refunded once
- **WHEN** the `UndoDecided` of kind CANCEL with `cancel_reason` SELLER_UNAVAILABLE and the channel PROVIDER is delivered twice
- **THEN** the payment has one refund of the full amount and the seller one deduction of the same amount
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/seller_unavailable_test.go` `TestSellerUnavailableRefundsAPaidOrderOnce`

#### Scenario: Seller ban: A payment that settled just before the cancel is refunded
- **WHEN** the `UndoDecided` of a cancel with this reason and the channel NONE arrives for a payment that is already `PAID`
- **THEN** the payment is refunded once in full and the seller gets no credit
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/seller_unavailable_test.go` `TestSellerUnavailableRefundsAPaymentSettledJustBeforeAPendingCancel`

#### Scenario: Seller ban: An unpaid or cash-on-delivery order moves no money
- **WHEN** the `UndoDecided` of a cancel with this reason and the channel NONE arrives for an open payment and for an order without a payment
- **THEN** the open payment is `CANCELLED` and no refund exists
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/seller_unavailable_test.go` `TestSellerUnavailableMovesNoMoneyForAnUnpaidOrder`

### Requirement: A late seller is reminded once

Every lifecycle sweep tick SHALL select at most 100 orders, earliest `ship_by` first, that are `Paid`, or `Pending` with cash on delivery, whose `ship_by` is before the time of the tick, that have no `ship_reminder_sent_at`, and whose seller is not banned. For each one it SHALL stamp `ship_reminder_sent_at` and write one `OrderShipReminder` outbox row in one transaction, and only if the order still meets these conditions at the moment of the write. The pass SHALL change nothing else of the order. A late order SHALL NOT be cancelled.

#### Scenario: Late shipment: A paid and a cash-on-delivery order are reminded after their ship-by date
- **WHEN** the ship-by date of a `Paid` order and of a `Pending` cash-on-delivery order is reached, and then passes
- **THEN** neither is reminded at the date itself, each has one `OrderShipReminder` row with its seller and its `ship_by` afterwards, and both keep their status
- **VERIFIED BY**: `contexts/ordering/order/internal/order/late_shipment_test.go` `TestALateOrderIsRemindedAfterItsShipByDate`

#### Scenario: Late shipment: Later sweeps do not remind again
- **WHEN** three more ticks run after the reminder
- **THEN** the order still has one `OrderShipReminder` row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/late_shipment_test.go` `TestALateOrderIsRemindedOnce`

#### Scenario: Late shipment: Two replicas send one reminder
- **WHEN** eight replicas stamp the same late order at the same time
- **THEN** one of them wins, the others get a status conflict, and one outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestConcurrentShipRemindersHaveOneWinner`

#### Scenario: Late shipment: Orders that need no reminder get none
- **WHEN** the ship-by date has passed for a shipped, a completed, a cancelled and an unpaid online order and for an order of a banned seller, and an order has no ship-by date
- **THEN** none of them is selected, a stamp is refused for each, and no outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestOnlyUnshippedOrdersOfActiveSellersAreLate`

#### Scenario: Late shipment: An order that ships after it was selected gets no reminder
- **WHEN** an order is selected as late and is shipped before it is stamped
- **THEN** the stamp is refused and no outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestAnOrderShippedAfterTheReadGetsNoReminder`

#### Scenario: Late shipment: The stamp and the event commit together
- **WHEN** building the outbox row fails
- **THEN** the order has no stamp and is still selected
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestAFailedShipReminderEventLeavesNoStamp`

#### Scenario: Late shipment: One tick handles one batch
- **WHEN** 105 orders are late
- **THEN** the first read returns the 100 with the earliest ship-by dates, and the read after they are stamped returns the other 5
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestLateShipmentsAreReadInBatches`

#### Scenario: Late shipment: A failed read stops no other pass
- **WHEN** the read of the late orders fails
- **THEN** the error is logged and every other pass of the tick does its work
- **VERIFIED BY**: `contexts/ordering/order/internal/order/lifecycle_isolation_test.go` `TestLifecyclePassThatCannotReadItsWorkStopsNoOtherPass`

#### Scenario: Late shipment: The running service writes the reminder
- **WHEN** the service runs its sweep while a paid order is late
- **THEN** exactly one `OrderShipReminder` row exists for the order after several ticks
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRemindsTheSellerOfALateOrderOnce`

### Requirement: Every voucher call that an order owes is made

When an order that holds a shop or platform voucher reaches `Paid`, reaches `Completed` as cash-on-delivery, or reaches `Cancelled`, the same transaction as the status change SHALL record on the order that its voucher holds are not yet settled and whether a commit or a release is owed (column `orders.voucher_settle_state`: 0 none, 1 commit owed, 2 release owed, written by the same SQL statement as the status change in `UpdateOrderStatusFrom`, the only status write, which the consumer, cancel, expiry, auto-complete and confirm paths all use). The order service SHALL still attempt the call inline (`CommitReservation` for `<order id>` and `platform:<checkout id>`, or `ReleaseReservation` under the platform-release rule) right after the change. The lifecycle sweep SHALL retry every order whose state is not 0, at most 100 per tick, until the call succeeds, then clear the state with a compare-and-set that does not clear a state changed meanwhile. A refused call (hold already released, expired or unknown) SHALL be treated as settled and logged. A failed inline call SHALL NOT fail or undo the status change. An order that is cancelled SHALL owe a release, also when its commit was still owed or done. When `promotion` does not answer, the pass of the sweep SHALL stop. The `PaymentSettled` consumer keeps committing inline and still returns its error for redelivery.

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
- **WHEN** the sweep calls `CommitReservation` for a hold that was released, or `ReleaseReservation` for an unknown hold, and promotion refuses
- **THEN** the state is cleared and a warning is logged naming the order id
- **VERIFIED BY**: `order` `internal/order` `TestSweepTreatsRefusedCommitAsSettled`

#### Scenario: Fulfilment: An order without a voucher is never marked
- **WHEN** an order with no `voucher_code` and no `platform_voucher_code` is paid, completed or cancelled
- **THEN** its `voucher_settle_state` stays 0 and the sweep makes no promotion call for it
- **VERIFIED BY**: `order` `internal/store` `TestVoucherSettleMarkIgnoresOrdersWithoutVoucher_Postgres`

#### Scenario: Fulfilment: A paid order that is later cancelled owes a release
- **WHEN** a paid online order is cancelled, once while its commit is still owed and once after it
- **THEN** `voucher_settle_state` is 2 in both cases, and a sweep that still holds the owed commit does not clear it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/voucher_settle_pg_test.go` `TestAPaidOrderThatIsCancelledOwesARelease`

#### Scenario: Fulfilment: The pass stops while promotion is down
- **WHEN** 150 orders owe a voucher call and `promotion` does not answer
- **THEN** the pass ends after the first call, and the next tick continues after the failed row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_settle_test.go` `TestTheVoucherPassStopsWhilePromotionIsDown`

#### Scenario: Fulfilment: A hold that always times out does not stop the others
- **WHEN** three orders owe a voucher commit and the call for the oldest one always ends with `DEADLINE_EXCEEDED`
- **THEN** within a few ticks the other two are settled, and the oldest one still owes its commit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_settle_test.go` `TestAHoldThatAlwaysTimesOutDoesNotStopTheOthers`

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

### Requirement: A shipment hands the order over with a code made by order

`CreateShipment` and `UpdateOrderStatus` to `Shipped` SHALL, in ONE store transaction, move the order to `Shipped` with the compare-and-set write (from `Paid`, or from `Pending` only when the order is cash-on-delivery), insert the shipment and write the `OrderShipped` outbox row. The shipment SHALL be created only if the status write won. For an order in any other status, or a `Pending` order that is not cash-on-delivery, the call SHALL fail with `FAILED_PRECONDITION`, create no shipment and leave the order unchanged. A failure of the shipment insert or of the outbox write SHALL roll the status change back.

`order` SHALL make the parcel code (`CC`, 9 random digits and a Luhn digit) and store it on the order, on the shipment and in the event. A code that is already in use SHALL be replaced by a new one and the whole transaction repeated, at most 5 transactions in total, after which the call SHALL fail with `INTERNAL`. No other failure SHALL be repeated. A `tracking_code` or `tracking_number` that is not blank SHALL be refused with `INVALID_ARGUMENT` / `TRACKING_CODE_NOT_ACCEPTED` after the access check and before the audit, on `UpdateOrderStatus` for every target status. The `carrier` of a request SHALL be ignored. The shipment SHALL have no carrier and no checkpoint.

#### Scenario: Shipping a cancelled order is refused

- **WHEN** the seller calls `CreateShipment` for an order the buyer has cancelled
- **THEN** the call fails with `failed_precondition`, no shipment exists for the order, and the order is still `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCreateShipment_CancelledOrderIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `CreateShipment` for their `Paid` order
- **THEN** the order is `Shipped`, the parcel code is returned as `tracking_code` and `GetShipmentTracking` by order id returns the shipment without a checkpoint
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_PaidOrderShips`; `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_Shipment`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a buyer who is not the order's seller and not an admin calls `CreateShipment`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentStrangerDenied`

#### Scenario: Fulfilment: The tracking code is optional in the database
- **WHEN** shipments with and without a tracking code are stored for an order
- **THEN** several shipments without a tracking code are accepted and a second shipment with an existing code is rejected
- **VERIFIED BY**: `order` `internal/store` `TestShipmentTrackingCodeIsOptionalAndUnique`

#### Scenario: Hand-over: Every way of shipping makes one parcel code
- **WHEN** one order is shipped with `CreateShipment` and another with `UpdateOrderStatus`
- **THEN** each order, its shipment and its `OrderShipped` event hold the same code of the form `CC` and 10 digits with a right check digit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestEveryHandOverMakesOneCode`

#### Scenario: Hand-over: There is no carrier and no checkpoint
- **WHEN** the seller ships an order
- **THEN** the shipment and the event name no carrier and the shipment has no checkpoint
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAHandOverHasNoCarrierAndNoCheckpoint`

#### Scenario: Hand-over: A typed tracking code is refused
- **WHEN** the seller or staff send a tracking code with `CreateShipment`, or a tracking number with `UpdateOrderStatus` to `Shipped` or `Completed`
- **THEN** the call fails with `TRACKING_CODE_NOT_ACCEPTED`, no audit call is made and the order is unchanged; a blank code and a carrier alone are accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/shipment_guard_test.go` `TestATypedCodeIsRefused`

#### Scenario: Hand-over: A taken code is made again
- **WHEN** the code that is made is already held by another order or shipment
- **THEN** a new code is made and one shipment and one `OrderShipped` row exist
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestATakenCodeIsMadeAgain`

#### Scenario: Hand-over: A lost claim is not repeated
- **WHEN** the compare-and-set write of the hand-over is lost
- **THEN** the call fails and the transaction runs once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestALostClaimIsNotRepeated`
