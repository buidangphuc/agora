# return-refund-settlement Specification

## Purpose
Defines how an approved RMA return actually refunds the buyer. `order` records the return's refund as a durable
fact, and `payment` applies it once to the order's payment and the seller's ledger. A return can never take
back more than the order and the payment still allow.

## Requirements

### Requirement: Refunding a return records one ReturnRefunded fact in the same transaction

A return SHALL move to `REFUNDED` only from `APPROVED`, as a compare-and-set on that status, whoever makes the move. In the same transaction it SHALL write one `ReturnRefunded` fact to `order.events` through `order`'s
outbox, keyed by the order id. The fact SHALL carry:

- the return id, the order id, the buyer and the seller;
- the `refund_amount` stored on the return (never a client-supplied amount);
- the order currency and the refund time.

Its event id SHALL be stable per return.

A return whose order was never paid online (the order has no paid time, e.g. cash on delivery) SHALL NOT be moved to
`REFUNDED`. The transition SHALL fail with `FAILED_PRECONDITION` and message `order was not paid online;
cash-on-delivery refunds are handled outside the system`, the return SHALL keep its status, and no fact SHALL be
written. Approving and rejecting such a return stay allowed. The write itself SHALL check the order's paid time under the
order row lock, so no caller, the sweep and the dispute consumer included, can refund such a return.

A transition that is refused or lost to a concurrent transition SHALL write no fact. Concurrent refunds of one return SHALL leave exactly one winner, the others failing with
`FAILED_PRECONDITION`. Only the order's seller, an admin, a dispute ruled for the buyer and the lifecycle sweep, once the
refund deadline of the return has passed, SHALL be able to make the transition. `order` SHALL NOT call `payment` to refund.

#### Scenario: Refunding an approved return emits one ReturnRefunded with the stored amount

- **WHEN** a buyer's return of 200000 on a paid order of 500000 is approved by the seller and then moved to
  `REFUNDED` by the seller through the gateway
- **THEN** the return reads `REFUNDED`
- **AND** `order.events` carries exactly one `ReturnRefunded` record for that return, keyed by the order id, with
  `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRefundedOutbox_Postgres`

#### Scenario: Refunding a pending return is refused and emits nothing

- **WHEN** the seller moves a `PENDING` return straight to `REFUNDED`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `PENDING`
- **AND** `order.events` carries no `ReturnRefunded` record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Concurrent refunds of one return emit one fact

- **WHEN** the seller sends eight concurrent `UpdateReturnStatus` calls moving one `APPROVED` return to `REFUNDED`
- **THEN** exactly one succeeds and the others fail with `FAILED_PRECONDITION`
- **AND** `order.events` carries exactly one `ReturnRefunded` record for that return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Refunding a return on an order never paid online is refused

- **WHEN** a cash-on-delivery order handed over by its seller without an online payment has an `APPROVED` return of
  200000, and the seller moves it to `REFUNDED` through the gateway
- **THEN** the call fails with `FAILED_PRECONDITION` and message `order was not paid online; cash-on-delivery refunds
  are handled outside the system`
- **AND** the return still reads `APPROVED`
- **AND** `order.events` carries no `ReturnRefunded` record for it, and `order.events.payment-settlement.dlq` has no
  record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestUpdateReturnStatus_CODRefundRefused`

#### Scenario: The buyer cannot refund their own return

- **WHEN** the buyer of an order moves its `APPROVED` return to `REFUNDED` through the gateway
- **THEN** the call fails with `PERMISSION_DENIED`, the return stays `APPROVED`, and no `ReturnRefunded` record is
  written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The store refuses a refund of an order never paid online

- **WHEN** a caller that skips the service checks moves the `APPROVED` return of a cash-on-delivery order to `REFUNDED`
- **THEN** the write fails, the return stays `APPROVED` and no `ReturnRefunded` row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestReturnEndingMatchesHowTheOrderWasPaid`

### Requirement: payment refunds a return exactly once from its fact

On `ReturnRefunded`, `payment` SHALL refund the order's payment by the return's `refund_amount`, as one refund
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
- **THEN** the return reads `REFUNDED` as soon as the call returns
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

### Requirement: A return never refunds more than the order and the payment still allow

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the order total minus the direct refunds of the order and minus the refund amounts of its returns
that are not `REJECTED`. Approving a rejected return again SHALL use the same remainder.

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order total.
- A rejected return SHALL free its amount for later returns.

When a `ReturnRefunded` asks for more than the payment's refundable remainder at the time it is applied (because a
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
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a rejected return of 500000 cannot be approved again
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

### Requirement: An approved return of an online-paid order is refunded by the system after the deadline

Every write that moves a return to `APPROVED` (the seller, an admin, the auto-approve pass, a dispute ruling) SHALL set
its `auto_refund_at` to the time of that write plus `RETURN_AUTO_REFUND_AFTER` when the order has a paid time, and SHALL
leave it empty otherwise. Every move out of `APPROVED` SHALL clear it. A return approved again after a rejection SHALL get
a new deadline.

The lifecycle sweep SHALL move every `APPROVED` return of an online-paid order whose `auto_refund_at` is at or before now to
`REFUNDED` as the system, at most 100 per run, oldest deadline first, through the same write as a seller refund. That write
commits the `ReturnRefunded` fact and the sales reversal. The seller's balance SHALL NOT delay the refund. A return that
another caller moved first SHALL be skipped, so one return is refunded at most once.

`OrderReturn.auto_refund_at` SHALL be set on reads only while the return is `APPROVED` and its order was paid online. No RPC
SHALL give a caller the system actor.

#### Scenario: Return endings: An approval stamps the refund deadline

- **WHEN** a return of an online-paid order moves to `APPROVED`, by a transition or by a re-approval after a rejection
- **THEN** its `auto_refund_at` is the time of that approval plus `RETURN_AUTO_REFUND_AFTER`
- **AND** a move to `REFUNDED` or `REJECTED` clears it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalStampsTheAutoRefundDeadline`

#### Scenario: Return endings: A cash-on-delivery approval gets no refund deadline

- **WHEN** a return of an order without a paid time moves to `APPROVED`, by either path
- **THEN** its `auto_refund_at` is empty and the sweep does not select it at any time
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalOfACashReturnHasNoDeadline`, `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundNeverTouchesACashReturn`

#### Scenario: Return endings: An approved online return left alone is refunded by the system

- **WHEN** a return of 200000 on an online-paid order is `APPROVED`, nobody answers, its `auto_refund_at` passes and the sweep runs
- **THEN** the return reads `REFUNDED` without `auto_refund_at`
- **AND** the outbox holds exactly one `ReturnRefunded` for it with `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestSweepLifecycleRefundsAnApprovedOnlineReturnPastItsDeadline`, `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`

#### Scenario: Return endings: An approved return inside its deadline is not refunded

- **WHEN** the sweep runs while the `auto_refund_at` of an `APPROVED` return is in the future
- **THEN** the return stays `APPROVED` and no `ReturnRefunded` exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBeforeDeadlineNoOp`

#### Scenario: Return endings: Concurrent sweeps and seller answers leave one ending

- **WHEN** eight sweeps, a seller refund and a seller rejection reach one `APPROVED` return past its deadline at the same time
- **THEN** exactly one of them moves the return and no sweep fails
- **AND** exactly one `ReturnRefunded` row exists when the return ends `REFUNDED`, and none when it ends `REJECTED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundRacesLeaveOneEnding`

#### Scenario: Return endings: The refund pass handles at most one batch per run

- **WHEN** 101 `APPROVED` returns are past their deadline and the sweep runs twice
- **THEN** the first run refunds 100 of them, oldest deadline first, and the second refunds the last one
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBatchBound`

#### Scenario: Return endings: The refund deadline is readable only while it applies

- **WHEN** the buyer and the seller read an `APPROVED` return of an online-paid order, then the same return once it is `REFUNDED`, and an `APPROVED` return of a cash-on-delivery order
- **THEN** only the first read carries `auto_refund_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAutoRefundDateOnTheWire`

#### Scenario: Return endings: A silent seller's approved return reaches the buyer's payment

- **WHEN** a buyer returns part of a paid order, the seller approves and does nothing, and the refund deadline passes
- **THEN** within the settle window the payment lists one `RETURN` refund of the return amount
- **AND** the seller has one `REFUND_DEDUCTION` for the return and the buyer has one refund notification
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`; `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnRefunded_RefundsOnceAndRedeliveryIsNoop`; `contexts/messaging/notification/internal/events/order_test.go` `TestReturnRefundedNotifiesBuyer`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestRedeliveredEventNotifiesOnce_Postgres`

### Requirement: A cash-on-delivery return is closed as refunded outside the system

The seller of the order or a member of staff with `return.decide` SHALL be able to move an `APPROVED` return to `SETTLED_OUTSIDE` with
`UpdateReturnStatus` when the order was never paid online. This records the claim that the buyer was refunded outside the
system. It SHALL be final, SHALL write no `ReturnRefunded` and no money entry, SHALL write one `ReturnSettledOutside` fact (return, order, buyer, seller, refund amount, time) to `order.events` in the same transaction, and SHALL keep counting against the order's
returnable remainder. For an order paid online the move SHALL fail with `FAILED_PRECONDITION` and reason
`RETURN_STATUS_NOT_ALLOWED`, and the return SHALL keep its status. An admin's move SHALL be audited like every admin return
change. The status SHALL be `RETURN_STATUS_SETTLED_OUTSIDE = 5` and the deadline `OrderReturn.auto_refund_at = 11`.

#### Scenario: Return endings: The seller closes an approved cash-on-delivery return

- **WHEN** the seller moves the `APPROVED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the return reads `SETTLED_OUTSIDE`, no `ReturnRefunded` row exists, and every later status change fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: A return paid online cannot be closed as refunded outside

- **WHEN** the seller moves the `APPROVED` return of an online-paid order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `APPROVED` with its refund deadline
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`, `contexts/ordering/order/internal/store/return_endings_test.go` `TestReturnEndingMatchesHowTheOrderWasPaid`

#### Scenario: Return endings: Only an approved return can be closed as refunded outside

- **WHEN** the seller moves a `PENDING` or a `REJECTED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return keeps its status
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: The buyer cannot close their own return

- **WHEN** the buyer moves the `APPROVED` return of their cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays `APPROVED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: An admin closing a return is audited once

- **WHEN** an admin with `return.decide` moves the `APPROVED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** one `return.admin_status_update` audit event with `to_status` `RETURN_STATUS_SETTLED_OUTSIDE` is written before the change
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAdminSettledOutsideIsAuditedOnce`

#### Scenario: Return endings: The new status and field keep fixed numbers

- **WHEN** the descriptor test reads `ReturnStatus` and `OrderReturn`
- **THEN** `RETURN_STATUS_SETTLED_OUTSIDE` is 5, `auto_refund_at` is field 11 of type Timestamp, and every earlier value and field is unchanged
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_EnumsHaveFixedNamesAndNumbers`, `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ReturnAndEventAdditionsAreFixed`

#### Scenario: COD claims: A settlement outside is announced once
- **WHEN** two callers move the same `APPROVED` cash return to `SETTLED_OUTSIDE` at the same time
- **THEN** one wins, one `ReturnSettledOutside` row exists, and the loser wrote nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestASettlementOutsideIsAnnouncedOnce`, `contexts/ordering/order/internal/events/envelope_test.go` `TestSettledOutsideEnvelopeMatchesContract`

#### Scenario: COD claims: A settlement outside moves no money
- **WHEN** payment and analytics consume a `ReturnSettledOutside` event
- **THEN** neither changes anything
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settled_outside_test.go` `TestASettlementOutsideMovesNoMoney`, `contexts/analytics/analytics/internal/events/settled_outside_test.go` `TestASettlementOutsideIsNoOrderFact`

### Requirement: The refund of a return is sent back through the provider

The refund that `payment` applies for a `ReturnRefunded` fact SHALL go back through the provider with the applied amount, once per return whatever the number of deliveries. A failed transfer SHALL NOT undo the return.

#### Scenario: Provider refund: a return refund is sent once with the applied amount
- **WHEN** the refund of 120000 for a return of an online order is delivered twice
- **THEN** the provider receives one refund of 120000 under the id `return:<return id>`, and no second one fails or is sent
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`
