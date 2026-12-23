## ADDED Requirements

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
- **VERIFIED BY**: `e2e/tests/e2e/features/order/return_refund_settlement.feature` `Return endings: A silent seller's approved return reaches the buyer's payment`

### Requirement: A cash-on-delivery return is closed as refunded outside the system

The seller of the order or an admin SHALL be able to move an `APPROVED` return to `SETTLED_OUTSIDE` with
`UpdateReturnStatus` when the order was never paid online. This records the claim that the buyer was refunded outside the
system. It SHALL be final, SHALL write no `ReturnRefunded` and no money entry, and SHALL keep counting against the order's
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

- **WHEN** an admin with `order.admin` moves the `APPROVED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** one `return.admin_status_update` audit event with `to_status` `RETURN_STATUS_SETTLED_OUTSIDE` is written before the change
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAdminSettledOutsideIsAuditedOnce`

#### Scenario: Return endings: The new status and field keep fixed numbers

- **WHEN** the descriptor test reads `ReturnStatus` and `OrderReturn`
- **THEN** `RETURN_STATUS_SETTLED_OUTSIDE` is 5, `auto_refund_at` is field 11 of type Timestamp, and every earlier value and field is unchanged
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_EnumsHaveFixedNamesAndNumbers`, `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ReturnAndEventAdditionsAreFixed`

## MODIFIED Requirements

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
