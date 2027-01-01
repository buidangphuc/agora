## MODIFIED Requirements

### Requirement: An approved return is decided by the system after the deadline

Every write that moves a return to `APPROVED` (the seller, staff, the auto-approve pass) SHALL set
its `auto_refund_at` to the time of that write plus `RETURN_AUTO_REFUND_AFTER`, however the order was paid. Every move out of `APPROVED` SHALL clear it.

The lifecycle sweep SHALL decide the refund of every `APPROVED` return whose `auto_refund_at` is at or before now
as the system, at most 100 per run, oldest deadline first, through the same write as a seller refund. That write
commits the undo, its events and the sales reversal. The seller's balance SHALL NOT delay the refund. A return that
another caller moved first SHALL be skipped, so one return is refunded at most once. The returns of a CANCELLED order SHALL neither be approved nor refunded by a sweep, and SHALL NOT take a place in its batch.

`ListOrderUndos` SHALL give `auto_refund_at` as the deadline of a return only while it is `APPROVED`. No RPC
SHALL give a caller the system actor.

#### Scenario: Return endings: An approval stamps the refund deadline

- **WHEN** a return of an online-paid order and one of a cash-on-delivery order move to `APPROVED`
- **THEN** the `auto_refund_at` of each is the time of that approval plus `RETURN_AUTO_REFUND_AFTER`
- **AND** a move to `REFUND_DECIDED` or `REJECTED` clears it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestApprovalStampsTheAutoRefundDeadline`

#### Scenario: Return endings: A cash return left alone is decided by the system

- **WHEN** an approved return of 200000 of a cash-on-delivery order passes its `auto_refund_at` and the sweep runs
- **THEN** the return reads `REFUND_DECIDED`, its undo is in SELLER_OWES, and one `UndoDecided` with the actor SYSTEM exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/auto_refund_test.go` `TestAutoRefundDecidesACashReturn`

#### Scenario: Return endings: An approved online return left alone is refunded by the system

- **WHEN** a return of 200000 on an online-paid order is `APPROVED`, nobody answers, its `auto_refund_at` passes and the sweep runs
- **THEN** the return reads `REFUND_DECIDED` and its `auto_refund_at` is empty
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

- **WHEN** the buyer and the seller list an `APPROVED` return of an online-paid order, then the same return once it is `REFUND_DECIDED`, and an `APPROVED` return of a cash-on-delivery order
- **THEN** the first and the last row have `auto_refund_at` as their deadline, the second has another stage without it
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

- **WHEN** 101 due PENDING and 101 due APPROVED returns of cancelled orders are older than one due return of each kind of other orders, and the sweep runs once
- **THEN** the two returns of the other orders are approved and refunded, and those of the cancelled ones are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancelled_sweep_test.go` `TestReturnsOfCancelledOrdersDoNotStarveTheSweep`

### Requirement: Deciding the refund of a return writes its undo in the same transaction

The refund of a return SHALL be decided only from `APPROVED`, as a compare-and-set on that status that moves it to `REFUND_DECIDED`, except by a ruling (`order-dispute-refund`). For an order paid online the same transaction
SHALL write the undo (`undo-record`), and `UndoDecided` and then `ReturnChanged` to `order.events` through `order`'s
outbox, keyed by the order id. `UndoDecided` SHALL carry the stored `refund_amount` of the return as `asked_value` (never a client-supplied amount) and
what goes back as `value`. Both event ids SHALL be stable per return.

The refund of a return whose order was never paid online (the order has no paid time, e.g. cash on delivery) SHALL be decided in the same way
and write the same events; its cash is followed by `cash-refund-claims`. Whether the order was paid online SHALL be read under the
order row lock.

A transition that is refused or lost to a concurrent transition SHALL write no fact. Concurrent refunds of one return SHALL leave exactly one winner, the others failing with
`FAILED_PRECONDITION`. Only the order's seller, a member of staff with `return.decide`, a dispute ruled for the buyer and the lifecycle sweep, once the
refund deadline of the return has passed, SHALL be able to decide it. `order` SHALL NOT call `payment` to refund.

#### Scenario: Refunding an approved return emits one undo with the stored amount

- **WHEN** a buyer's return of 200000 on a paid order of 500000 is approved by the seller and then moved to
  `REFUND_DECIDED` by the seller through the gateway
- **THEN** the return reads `REFUND_DECIDED`
- **AND** `order.events` carries exactly one `UndoDecided` record for that return, keyed by the order id, with
  `asked_value` and `value` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestADecidedReturnWritesOneUndoDecided_Postgres`

#### Scenario: Refunding a pending return is refused and emits nothing

- **WHEN** the seller moves a `PENDING` return straight to `REFUND_DECIDED`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `PENDING`
- **AND** `order.events` carries no `UndoDecided` record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Concurrent refunds of one return emit one fact

- **WHEN** the seller sends eight concurrent `DecideReturn` calls moving one `APPROVED` return to `REFUND_DECIDED`
- **THEN** exactly one succeeds and the others fail with `FAILED_PRECONDITION`
- **AND** `order.events` carries exactly one `UndoDecided` record for that return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Refunding a return on an order never paid online leaves the cash to the seller

- **WHEN** a cash-on-delivery order handed over by its seller without an online payment has an `APPROVED` return of
  200000, and the seller refunds it through the gateway
- **THEN** the return reads `REFUND_DECIDED` and its undo is in SELLER_OWES
- **AND** `order.events` carries one `UndoDecided` with the channel SELLER_CASH for it, and `order.events.payment-settlement.dlq` has no
  record for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_refund_test.go` `TestARefundOfACashReturnLeavesTheCashToTheSeller`

#### Scenario: The buyer cannot refund their own return

- **WHEN** the buyer of an order moves its `APPROVED` return to `REFUND_DECIDED` through the gateway
- **THEN** the call fails with permission denied (`PERMISSION_DENIED`), the return stays `APPROVED`, and no `UndoDecided` record is
  written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Return endings: The way of paying decides the channel

- **WHEN** the approved returns of an order paid online and of a cash-on-delivery order are decided through the store
- **THEN** the first undo has the channel PROVIDER, the second the channel SELLER_CASH, and each one `UndoDecided` row
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_endings_test.go` `TestTheWayOfPayingDecidesTheChannel`

### Requirement: A return asks for at most what the order still allows

`order` SHALL refuse a `CreateReturnRequest` with `INVALID_ARGUMENT` when its refund amount exceeds the order's
returnable remainder: the value of the order minus what is undone of it (`undo-record`) and minus the amounts of its returns that are
`PENDING` or `APPROVED`. A ruling on a rejected return SHALL give at most the same remainder, and SHALL be refused only when it is 0 (`order-dispute-refund`).

- A request without an amount SHALL default to the remainder. A remainder of 0 SHALL refuse the request with
  `FAILED_PRECONDITION`.
- The check SHALL be serialised per order, so concurrent requests never exceed the order value.
- A rejected return SHALL free its amount for later returns.

`payment` SHALL book the undo of a return with exactly the value that `order` decided, whatever other undos of the order are booked, or refuse it with a code (`undo-booking`). It SHALL NOT cut it.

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
- **AND** the order has five returns totalling 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_cas_test.go` `TestReturnRepoContract_Postgres`

#### Scenario: Goodwill: A return can ask only for what a goodwill refund left

- **WHEN** 100000 of a shipped order of 500000 was given back and the buyer requests a return
- **THEN** a return of 500000 is refused, one without an amount asks for 400000, and a ruling on a return of 500000 that was rejected before the refund gives 400000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft`

## REMOVED Requirements

### Requirement: An order's returns are listed to the order's parties

**Reason**: `ListOrderReturns` is gone.

**Migration**: `undo-stages` "The parties and staff read one list per order": the same readers get the returns with their refunds, cancels and goodwill refunds from `ListOrderUndos`, and everybody else `PERMISSION_DENIED`.
