# return-refund-settlement Specification

## Purpose
Defines how an approved RMA return actually refunds the buyer. `order` records the return's refund as a durable
fact, and `payment` applies it once to the order's payment and the seller's ledger. A return can never take
back more than the order and the payment still allow.

## Requirements

### Requirement: payment refunds a return exactly once from its fact

On `UndoDecided` or `ReturnRefunded` of a return, whichever comes first, `payment` SHALL refund the order's payment by the decided value, as one refund
with id `return:<return_id>`, source `RETURN` and reason `return_refunded`. That refund SHALL write the deduction for
the credited seller exactly as `seller-refund-deduction` requires. This SHALL hold:

- whichever of the return's refund and the order's credit is applied first;
- when `payment` was unavailable at the time of the refund;
- when the fact is redelivered or replayed (it then refunds and deducts nothing more);
- when one order has several returns, which refund cumulatively.

#### Scenario: An RMA refund refunds the buyer and deducts the seller

- **WHEN** the seller of a credited paid order of 500000 approves and refunds the buyer's return of 200000 through the
  gateway
- **THEN** within the settle window the buyer's `GetPayment` reads `PARTIALLY_REFUNDED` with a refunded amount of
  200000
- **AND** it lists one refund with source `RETURN` whose source id is the return id
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -200000, referencing `return:<return_id>`

#### Scenario: An RMA refund while payment is stopped is applied when it restarts

- **WHEN** `payment` is stopped, the seller of a credited paid order of 500000 refunds an approved return of
  200000 through the gateway, and `payment` is started again
- **THEN** the return reads `REFUND_DECIDED` as soon as the call returns
- **AND** after the restart, within the settle window, the payment reads `PARTIALLY_REFUNDED` with a refunded amount
  of 200000, and the seller has exactly one `REFUND_DEDUCTION` of -200000 for the return
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`; `contexts/payment/payment/internal/app/restart_test.go` `TestAReturnRefundedWhileTheServiceIsStoppedIsAppliedOnceAfterItStartsAgain`

#### Scenario: A redelivered ReturnRefunded does not refund again

- **WHEN** a return's refund has been applied and its `ReturnRefunded` record is produced to `order.events` again,
  byte for byte
- **THEN** after a sentinel order of the same seller is credited, the payment still lists one refund for the return
  and has the same refunded amount
- **AND** the seller still has exactly one `REFUND_DEDUCTION` for the return
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_RefundsOnceAndRedeliveryIsNoop`

#### Scenario: Two returns on one order refund cumulatively

- **WHEN** a credited paid order of 500000 has two returns, of 200000 and 300000, and the seller approves and refunds
  the first and then the second
- **THEN** after the first the payment reads `PARTIALLY_REFUNDED` with 200000 refunded
- **AND** after the second it reads `REFUNDED` with 500000 refunded and two `RETURN` refunds
- **AND** the seller has two `REFUND_DEDUCTION` entries, -200000 and -300000, each referencing its return
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_TwoReturnsRefundCumulatively`

#### Scenario: A return refund and a cancel of the same paid order refund the payment once in total

- **WHEN** the seller of a credited paid order of 500000 refunds an approved return of 200000, and the buyer then
  cancels the order
- **THEN** within the settle window the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** it lists exactly one `RETURN` refund and one `ORDER_CANCEL` refund, whose applied amounts sum to 500000
- **AND** the seller's `REFUND_DEDUCTION` entries for the order sum to -500000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_ThenCancelRefundsTheRemainder`

### Requirement: A return never refunds more than the order and the payment still allow

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the value of the order minus what is undone of it (`undo-record`) and minus the amounts of its returns that are
`PENDING` or `APPROVED`. A ruling on a rejected return SHALL use the same remainder.

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its amount for later returns.

When a decided return asks for more than the payment's refundable remainder at the time it is applied (because a
seller or admin refund, or a cancellation, took part of it), `payment` SHALL refund only the remainder and record
the refund with the return's amount as requested and the remainder as applied. When nothing remains, the refund SHALL
be recorded with an applied amount of 0 and no deduction. Such a fact SHALL NOT be dead-lettered.

#### Scenario: A return above the order's remaining returnable amount is refused

- **WHEN** a paid order of 500000 has an open return of 300000 and the buyer requests a second return of 300000
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** a second return of 200000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: A rejected return frees its amount for a new return

- **WHEN** a paid order of 500000 has a return of 500000 that the seller rejects, and the buyer then requests a return
  of 500000
- **THEN** the new return is accepted as `PENDING`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: Concurrent return requests cannot exceed the order total

- **WHEN** the buyer of a paid order of 500000 sends eight concurrent return requests of 100000
- **THEN** exactly five are accepted and three fail with `INVALID_ARGUMENT`
- **AND** `ListOrderReturns` lists five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: An RMA refund larger than what remains refunds only the remainder

- **WHEN** a credited paid order of 500000 has an approved return of 300000, its seller refunds 400000 of the payment
  directly, and the seller then refunds the return
- **THEN** within the settle window the payment reads `REFUNDED` with a refunded amount of 500000
- **AND** the return's refund lists requested 300000 and applied 100000
- **AND** the seller's deductions for the order are -400000 and -100000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_ClampsAfterADirectRefund`

#### Scenario: An RMA refund after the payment was fully refunded records nothing to refund

- **WHEN** the seller of a credited paid order of 500000 refunds the payment in full directly, and then approves and
  refunds a return of 200000 on that order
- **THEN** within the settle window the payment stays `REFUNDED` with a refunded amount of 500000
- **AND** it lists the return's refund with requested 200000 and applied 0
- **AND** the seller has no `REFUND_DEDUCTION` for the return
- **AND** `order.events.payment-settlement.dlq` has no record for it
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_ClampsAfterADirectRefund`

#### Scenario: Direct refund: A return can ask only for what a direct refund left

- **WHEN** 100000 of a paid order of 500000 was refunded directly and the buyer requests a return
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a ruling cannot refund a rejected return of 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/direct_refund_test.go` `TestAReturnCanAskOnlyForWhatADirectRefundLeft`

### Requirement: A ReturnRefunded that cannot be applied is parked

`order` never emits a `ReturnRefunded` for an order that was not paid online, so this is a defensive fallback.
A `ReturnRefunded` that is well-formed but whose order has no `PAID`, `PARTIALLY_REFUNDED` or `REFUNDED` payment SHALL
be parked on `order.events.payment-settlement.dlq` and write nothing. The same SHALL apply to a `ReturnRefunded` that lacks a return id or an order id,
or has a non-positive amount. Later records SHALL still be applied.

#### Scenario: A ReturnRefunded for an order without a paid payment is dead-lettered

- **WHEN** a well-formed `ReturnRefunded` record for an order that has no paid payment is produced to `order.events`,
  followed by a paid order
- **THEN** the record appears on `order.events.payment-settlement.dlq` and no refund is written
- **AND** the paid order's seller is credited once
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_UnapplicableFactsAreDeadLettered`

### Requirement: An order's returns are listed to the order's parties

`ListOrderReturns` SHALL return all returns of an order, newest first, to three callers:

- the order's buyer;
- the order's seller;
- a user with `return.view`.

Every other caller SHALL get `PERMISSION_DENIED`. An unknown order SHALL fail with `NOT_FOUND`. The gateway SHALL
route it without logic of its own.

#### Scenario: The seller lists the returns of their order

- **WHEN** a paid order has two returns and its seller calls `ListOrderReturns` through the gateway
- **THEN** both returns are listed newest first, each with its reason, refund amount and status

#### Scenario: Another buyer cannot list the returns of an order

- **WHEN** a buyer who did not place the order calls `ListOrderReturns` for it through the gateway
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestListOrderReturns_Handler`

### Requirement: The refund of a return is sent back through the provider

The refund that `payment` applies for a `ReturnRefunded` fact SHALL go back through the provider with the applied amount, once per return whatever the number of deliveries. A failed transfer SHALL NOT undo the return.

#### Scenario: Provider refund: a return refund is sent once with the applied amount
- **WHEN** the refund of 120000 for a return of an online order is delivered twice
- **THEN** the provider receives one refund of 120000 under the id `return:<return id>`, and no second one fails or is sent
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`

### Requirement: Deciding the refund of a return writes its fact in the same transaction

The refund of a return SHALL be decided only from `APPROVED`, as a compare-and-set on that status that moves it to `REFUND_DECIDED`, except by a ruling (`order-dispute-refund`). For an order paid online the same transaction
SHALL write the undo (`undo-record`), `UndoDecided` and then one `ReturnRefunded` fact to `order.events` through `order`'s
outbox, keyed by the order id. The fact SHALL carry:

- the return id, the order id, the buyer and the seller;
- the `refund_amount` stored on the return (never a client-supplied amount);
- the order currency and the refund time.

Its event id SHALL be stable per return.

The refund of a return whose order was never paid online (the order has no paid time, e.g. cash on delivery) SHALL be decided in the same way
and SHALL write no `ReturnRefunded`; its cash is followed by `cash-refund-claims`. Whether the order was paid online SHALL be read under the
order row lock.

A transition that is refused or lost to a concurrent transition SHALL write no fact. Concurrent refunds of one return SHALL leave exactly one winner, the others failing with
`FAILED_PRECONDITION`. Only the order's seller, a member of staff with `return.decide`, a dispute ruled for the buyer and the lifecycle sweep, once the
refund deadline of the return has passed, SHALL be able to decide it. `order` SHALL NOT call `payment` to refund.

#### Scenario: Refunding an approved return emits one ReturnRefunded with the stored amount

- **WHEN** a buyer's return of 200000 on a paid order of 500000 is approved by the seller and then moved to
  `REFUND_DECIDED` by the seller through the gateway
- **THEN** the return reads `REFUND_DECIDED`
- **AND** `order.events` carries exactly one `ReturnRefunded` record for that return, keyed by the order id, with
  `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRefundedOutbox_Postgres`

#### Scenario: Refunding a pending return is refused and emits nothing

- **WHEN** the seller moves a `PENDING` return straight to `REFUND_DECIDED`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `PENDING`
- **AND** `order.events` carries no `ReturnRefunded` record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Concurrent refunds of one return emit one fact

- **WHEN** the seller sends eight concurrent `DecideReturn` calls moving one `APPROVED` return to `REFUND_DECIDED`
- **THEN** exactly one succeeds and the others fail with `FAILED_PRECONDITION`
- **AND** `order.events` carries exactly one `ReturnRefunded` record for that return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Refunding a return on an order never paid online writes no ReturnRefunded

- **WHEN** a cash-on-delivery order handed over by its seller without an online payment has an `APPROVED` return of
  200000, and the seller refunds it through the gateway
- **THEN** the return reads `REFUND_DECIDED` with `money_state` SELLER_OWES
- **AND** `order.events` carries `UndoDecided` and no `ReturnRefunded` record for it, and `order.events.payment-settlement.dlq` has no
  record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestARefundOfACashReturnWritesNoReturnRefunded`

#### Scenario: The buyer cannot refund their own return

- **WHEN** the buyer of an order moves its `APPROVED` return to `REFUND_DECIDED` through the gateway
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`), the return stays `APPROVED`, and no `ReturnRefunded` record is
  written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The way of paying decides the channel

- **WHEN** the approved returns of an order paid online and of a cash-on-delivery order are decided through the store
- **THEN** the first undo has the channel PROVIDER and one `ReturnRefunded` row, the second the channel SELLER_CASH and none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestTheWayOfPayingDecidesTheChannel`

### Requirement: An approved return is decided by the system after the deadline

Every write that moves a return to `APPROVED` (the seller, staff, the auto-approve pass) SHALL set
its `auto_refund_at` to the time of that write plus `RETURN_AUTO_REFUND_AFTER`, however the order was paid. Every move out of `APPROVED` SHALL clear it.

The lifecycle sweep SHALL decide the refund of every `APPROVED` return whose `auto_refund_at` is at or before now
as the system, at most 100 per run, oldest deadline first, through the same write as a seller refund. That write
commits the undo, its events and the sales reversal. The seller's balance SHALL NOT delay the refund. A return that
another caller moved first SHALL be skipped, so one return is refunded at most once.

`OrderReturn.auto_refund_at` SHALL be set on reads only while the return is `APPROVED`. No RPC
SHALL give a caller the system actor.

#### Scenario: Return endings: An approval stamps the refund deadline

- **WHEN** a return of an online-paid order and one of a cash-on-delivery order move to `APPROVED`
- **THEN** the `auto_refund_at` of each is the time of that approval plus `RETURN_AUTO_REFUND_AFTER`
- **AND** a move to `REFUND_DECIDED` or `REJECTED` clears it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalStampsTheAutoRefundDeadline`

#### Scenario: Return endings: A cash return left alone is decided by the system

- **WHEN** an approved return of 200000 of a cash-on-delivery order passes its `auto_refund_at` and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` with `money_state` SELLER_OWES, and no `ReturnRefunded` exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundDecidesACashReturn`

#### Scenario: Return endings: An approved online return left alone is refunded by the system

- **WHEN** a return of 200000 on an online-paid order is `APPROVED`, nobody answers, its `auto_refund_at` passes and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` without `auto_refund_at`
- **AND** the outbox holds exactly one `ReturnRefunded` for it with `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestSweepLifecycleRefundsAnApprovedOnlineReturnPastItsDeadline`, `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`

#### Scenario: Return endings: An approved return inside its deadline is not refunded

- **WHEN** the sweep runs while the `auto_refund_at` of an `APPROVED` return is in the future
- **THEN** the return stays `APPROVED` and no `ReturnRefunded` exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBeforeDeadlineNoOp`

#### Scenario: Return endings: Concurrent sweeps and seller answers leave one ending

- **WHEN** eight sweeps, a seller refund and a seller rejection reach one `APPROVED` return past its deadline at the same time
- **THEN** exactly one of them moves the return and no sweep fails
- **AND** exactly one `ReturnRefunded` row exists when the return ends `REFUND_DECIDED`, and none when it ends `REJECTED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundRacesLeaveOneEnding`

#### Scenario: Return endings: The refund pass handles at most one batch per run

- **WHEN** 101 `APPROVED` returns are past their deadline and the sweep runs twice
- **THEN** the first run refunds 100 of them, oldest deadline first, and the second refunds the last one
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBatchBound`

#### Scenario: Return endings: The refund deadline is readable only while it applies

- **WHEN** the buyer and the seller read an `APPROVED` return of an online-paid order, then the same return once it is `REFUND_DECIDED`, and an `APPROVED` return of a cash-on-delivery order
- **THEN** the first and the last read carry `auto_refund_at`, the second does not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAutoRefundDateOnTheWire`

#### Scenario: Return endings: A silent seller's approved return reaches the buyer's payment

- **WHEN** a buyer returns part of a paid order, the seller approves and does nothing, and the refund deadline passes
- **THEN** within the settle window the payment lists one `RETURN` refund of the return amount
- **AND** the seller has one `REFUND_DEDUCTION` for the return and the buyer has one refund notification
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`; `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_RefundsOnceAndRedeliveryIsNoop`; `contexts/messaging/notification/internal/events/order_test.go` `TestReturnRefundedNotifiesBuyer`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: Return endings: Nobody can ask for the decision of the system

- **WHEN** the buyer of an approved return calls `DecideReturn` before its deadline
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`) and the return stays `APPROVED` with its `auto_refund_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`
