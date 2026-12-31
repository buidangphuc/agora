## MODIFIED Requirements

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
