## ADDED Requirements

### Requirement: A hand-over gives the order a parcel code made by order

`UpdateOrderStatus` to `Shipped` SHALL, in ONE store transaction, move the order to `Shipped` with the compare-and-set write (from `Paid`, or from `Pending` only when the order is cash-on-delivery) and write the `OrderShipped` outbox row. For an order in any other status, or a `Pending` order that is not cash-on-delivery, the call SHALL fail with `FAILED_PRECONDITION` and leave the order unchanged. A failure of the outbox write SHALL roll the status change back.

`order` SHALL make the parcel code (`CC`, 9 random digits and a Luhn digit) and store it on the order and in the event. A code that is already in use SHALL be replaced by a new one and the whole transaction repeated, at most 5 transactions in total, after which the call SHALL fail with `INTERNAL`. No other failure SHALL be repeated. `order` SHALL NOT read or write the tables `shipments` and `shipment_checkpoints`; they stay for one release so that a rollback works.

#### Scenario: Shipping a cancelled order is refused
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for an order the buyer has cancelled
- **THEN** the call fails with `failed_precondition`, no `OrderShipped` row exists and the order is still `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestAnOrderThatCannotShipIsRefused`

#### Scenario: Fulfilment: A paid order ships through one transaction
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Paid` order
- **THEN** the order is `Shipped` and the buyer reads the parcel code as `tracking_number`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestAnOrderShipsOnce`; `contexts/ordering/order/internal/rpc/order_test.go` `TestTheBuyerReadsTheParcelCode`

#### Scenario: Fulfilment: A non-seller cannot create a shipment
- **WHEN** a user who is not the order's seller and holds no `order.edit` calls `UpdateOrderStatus` to `Shipped`
- **THEN** the call fails with `permission_denied` and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestAStrangerCannotShip`

#### Scenario: Fulfilment: The tracking code is optional in the database
- **WHEN** shipments with and without a tracking code are stored for an order
- **THEN** several shipments without a tracking code are accepted and a second shipment with an existing code is rejected
- **VERIFIED BY**: `order` `internal/store` `TestShipmentTrackingCodeIsOptionalAndUnique`

#### Scenario: Hand-over: Every way of shipping makes one parcel code
- **WHEN** two orders are handed over
- **THEN** each order and its `OrderShipped` event hold the same code of the form `CC` and 10 digits with a right check digit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestEveryHandOverMakesOneCode`

#### Scenario: Hand-over: No shipment is written
- **WHEN** the seller ships an order
- **THEN** the table `shipments` holds no row and one `OrderShipped` row holds the code of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestAHandOverWritesNoShipment`

#### Scenario: Hand-over: A taken code is made again
- **WHEN** the code that is made is already held by another order
- **THEN** a new code is made and one `OrderShipped` row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestATakenCodeIsMadeAgain`

#### Scenario: Hand-over: A lost claim is not repeated
- **WHEN** the compare-and-set write of the hand-over is lost
- **THEN** the call fails and the transaction runs once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestALostClaimIsNotRepeated`

## MODIFIED Requirements

### Requirement: Order status changes follow one transition table with actor classes

`order` SHALL accept a status change only if it is in this table, made by an allowed actor class:

| From | To | Actor |
|---|---|---|
| `Pending` | `Paid` | system: the payment-settlement consumer only |
| `Pending` | `Shipped` | seller (`UpdateOrderStatus`), and only when `payment_method` is COD (`PAYMENT_METHOD_COD`, or the legacy value 0) |
| `Paid` | `Shipped` | seller (`UpdateOrderStatus`) |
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
write itself and SHALL be the same guard for every hand-over, so a non-COD `Pending` order is never
`Shipped` by any caller or race and gets `FAILED_PRECONDITION`. `UpdateOrderStatus` to `Shipped` SHALL write the
`OrderShipped` outbox row in the same transaction as the status change.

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
- **THEN** the order is `Shipped` with the parcel code that `order` made, exactly one `OrderShipped` outbox row exists for it and a later hand-over is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestEveryHandOverMakesOneCode`; `contexts/ordering/order/internal/order` `TestAShippedOrderIsNotShippedAgain`

#### Scenario: Fulfilment: UpdateOrderStatus ships a COD order from Pending
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` on their `Pending` COD order
- **THEN** the order is `Shipped`, one `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShipsCODFromPending`

#### Scenario: Fulfilment: UpdateOrderStatus cannot ship an unpaid online-pay order
- **WHEN** the seller or an admin calls `UpdateOrderStatus` to `Shipped` on a `Pending` order with an online payment method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no `OrderShipped` row exists
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShippedPendingOnlineRefused`

#### Scenario: Fulfilment: A shipment is refused for an order already shipped through UpdateOrderStatus
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for an order already `Shipped`
- **THEN** the call fails with `failed_precondition`, the parcel code is unchanged and the order has exactly one `OrderShipped` outbox row
- **VERIFIED BY**: `order` `internal/order` `TestAShippedOrderIsNotShippedAgain`

#### Scenario: Fulfilment: A COD order is shipped from Pending
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for their `Pending` order whose payment method is COD
- **THEN** the order is `Shipped` and one `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShipsCODFromPending`

#### Scenario: Fulfilment: A legacy order with payment method 0 counts as COD
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for a `Pending` order whose stored payment method is 0
- **THEN** the order is `Shipped` and one `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `order` `internal/order` `TestAnOrderShipsOnce`

#### Scenario: Fulfilment: An unpaid online-pay order cannot be shipped
- **WHEN** the seller calls `UpdateOrderStatus` to `Shipped` for a `Pending` order whose payment method is an online method
- **THEN** the call fails with `failed_precondition`, the order is still `Pending` and no `OrderShipped` row exists
- **VERIFIED BY**: `order` `internal/order` `TestUpdateOrderStatusShippedPendingOnlineRefused`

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

Every status write (`UpdateOrderStatus`, `CancelOrder`, `ForceFailSaga` and the payment consumer)
SHALL apply only if the order is still in one of the statuses the transition allows at the moment of the write, decided
by the write itself and not by an earlier read. Of two racing conflicting writes exactly one SHALL succeed and the other
SHALL fail with `FAILED_PRECONDITION` (or, for the consumer, be ignored). Writes that already emit an outbox event with
the transition (`Paid`, `Shipped`) SHALL keep doing so in the same transaction, and `UpdateOrderStatus` to `Shipped` SHALL now emit `OrderShipped` too. For a hand-over the status write, the parcel code and the `OrderShipped` row
SHALL commit together or not at all. The database SHALL reject any `orders.status` outside `Pending..Cancelled`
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
- **WHEN** every one of the 5 parcel codes made for the hand-over of a `Paid` order is already in use
- **THEN** the call fails, the order is still `Paid` without a code and no `OrderShipped` outbox row exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/handover_test.go` `TestFiveTakenCodesGiveUp`; `contexts/ordering/order/internal/rpc/shipment_guard_test.go` `TestFiveTakenCodesAnswerInternal`

#### Scenario: Fulfilment: Status, shipment, checkpoints and outbox row commit together
- **WHEN** the seller ships a `Paid` order
- **THEN** the order status `Shipped` and one `OrderShipped` outbox row are visible after the same single transaction, and when the outbox write is forced to fail neither is present
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestTheHandOverCommitsWithItsEvent`

#### Scenario: Fulfilment: A losing status write creates no shipment
- **WHEN** the seller hands over an order that the buyer has cancelled first
- **THEN** the call fails with `failed_precondition` and no `OrderShipped` row exists
- **VERIFIED BY**: `order` `internal/order` `TestAnOrderThatCannotShipIsRefused`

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
- **THEN** a shipped order stays `Shipped` with no `OrderCancelled`, or a cancelled order stays `Cancelled` and the seller gets an invalid-status error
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

## REMOVED Requirements

### Requirement: A shipment hands the order over with a code made by order

**Reason**: `CreateShipment` and the typed tracking code are gone; no shipment row is written.

**Migration**: Hand over with `UpdateOrderStatus` to `SHIPPED`; `logistics` owns the parcel.
