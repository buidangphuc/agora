## MODIFIED Requirements

### Requirement: An approved return is decided by the system after the deadline

Every write that moves a return to `APPROVED` (the seller, staff, the auto-approve pass) SHALL set
its `auto_refund_at` to the time of that write plus `RETURN_AUTO_REFUND_AFTER`, however the order was paid. Every move out of `APPROVED` SHALL clear it.

The lifecycle sweep SHALL decide the refund of every `APPROVED` return whose `auto_refund_at` is at or before now
as the system, at most 100 per run, oldest deadline first, through the same write as a seller refund. That write
commits the undo, its events and the sales reversal. The seller's balance SHALL NOT delay the refund. A return that
another caller moved first SHALL be skipped, so one return is refunded at most once. The returns of a CANCELLED order SHALL neither be approved nor refunded by a sweep, and SHALL NOT take a place in its batch.

`OrderReturn.auto_refund_at` SHALL be set on reads only while the return is `APPROVED`. No RPC
SHALL give a caller the system actor.

#### Scenario: Return endings: An approval stamps the refund deadline

- **WHEN** a return of an online-paid order and one of a cash-on-delivery order move to `APPROVED`
- **THEN** the `auto_refund_at` of each is the time of that approval plus `RETURN_AUTO_REFUND_AFTER`
- **AND** a move to `REFUND_DECIDED` or `REJECTED` clears it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalStampsTheAutoRefundDeadline`

#### Scenario: Return endings: A cash return left alone is decided by the system

- **WHEN** an approved return of 200000 of a cash-on-delivery order passes its `auto_refund_at` and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` with `money_state` SELLER_OWES, and one `UndoDecided` with the actor SYSTEM exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundDecidesACashReturn`

#### Scenario: Return endings: An approved online return left alone is refunded by the system

- **WHEN** a return of 200000 on an online-paid order is `APPROVED`, nobody answers, its `auto_refund_at` passes and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` without `auto_refund_at`
- **AND** the outbox holds exactly one `UndoDecided` for it with the value 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestSweepLifecycleRefundsAnApprovedOnlineReturnPastItsDeadline`, `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`

#### Scenario: Return endings: An approved return inside its deadline is not refunded

- **WHEN** the sweep runs while the `auto_refund_at` of an `APPROVED` return is in the future
- **THEN** the return stays `APPROVED` and no `UndoDecided` exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundBeforeDeadlineNoOp`

#### Scenario: Return endings: Concurrent sweeps and seller answers leave one ending

- **WHEN** eight sweeps, a seller refund and a seller rejection reach one `APPROVED` return past its deadline at the same time
- **THEN** exactly one of them moves the return and no sweep fails
- **AND** exactly one `UndoDecided` row exists when the return ends `REFUND_DECIDED`, and none when it ends `REJECTED`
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
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRefundsAnApprovedReturnLeftPastTheDeadline`; `contexts/payment/payment/internal/settlement/return_test.go` `TestReturnUndo_RefundsOnceAndRedeliveryIsNoop`; `contexts/messaging/notification/internal/events/order_test.go` `TestADecidedReturnNamesWhatGoesBack`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: Return endings: Nobody can ask for the decision of the system

- **WHEN** the buyer of an approved return calls `DecideReturn` before its deadline
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`) and the return stays `APPROVED` with its `auto_refund_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`

#### Scenario: Return endings: Returns of cancelled orders do not starve the sweep

- **WHEN** 101 due returns of cancelled orders, of which some are PENDING and some APPROVED, are older than one due return of each kind of other orders, and the sweep runs once
- **THEN** the two returns of the other orders are approved and refunded, and those of the cancelled ones are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestReturnsOfCancelledOrdersDoNotStarveTheSweep`
