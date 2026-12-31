## ADDED Requirements

### Requirement: can_escalate says whether the buyer can dispute a return

`CreateReturnRequest`, `GetReturnRequest`, `DecideReturn`, the cash RPCs and `ListOrderReturns` SHALL set `OrderReturn.can_escalate` to true only in these cases: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection is less than 7 days old; its cash is in SELLER_OWES and the return was approved 3 days ago or more; its cash is in SELLER_SAYS_PAID for less than 7 days. In every other case it SHALL be false. The age of a rejection SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets, the age of an approval from the same column before the decision, stored on the undo, and the age of a report of cash from the undo. It SHALL be computed from the order at the time of the read, never stored, and any value sent by a client SHALL be ignored.

#### Scenario: Order receipt: A rejected return on a shipped order can escalate
- **WHEN** the seller rejects a return on a SHIPPED order and the buyer reads it with `GetReturnRequest`
- **THEN** the return reads REJECTED with `can_escalate` true
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`

#### Scenario: Order receipt: A rejected return inside the window after completion can escalate
- **WHEN** the order is COMPLETED, the window is open, and the buyer reads its REJECTED return
- **THEN** `can_escalate` is true
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateRejectedInsideWindow`

#### Scenario: Order receipt: A rejected return cannot escalate after the window closes
- **WHEN** the order is COMPLETED, its `return_window_ends_at` has passed, and the buyer reads its REJECTED return
- **THEN** `can_escalate` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateFalseAfterWindowCloses`

#### Scenario: Order receipt: A return that is not rejected cannot escalate
- **WHEN** the buyer reads a PENDING, an APPROVED and a REFUND_DECIDED return on a SHIPPED order
- **THEN** each reads `can_escalate` false
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateFalseUnlessRejected`

#### Scenario: Order receipt: ListOrderReturns computes can_escalate per return
- **WHEN** an order has one REJECTED and one PENDING return and the buyer calls `ListOrderReturns`
- **THEN** the REJECTED return reads `can_escalate` true and the PENDING one false
- **VERIFIED BY**: `order` `internal/rpc` `TestListOrderReturnsCanEscalatePerReturn`

#### Scenario: Order receipt: A client-sent can_escalate is ignored
- **WHEN** a buyer sends `CreateReturnRequest` with `can_escalate` true in the request body
- **THEN** the created PENDING return reads `can_escalate` false
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateReturnIgnoresClientCanEscalate`

#### Scenario: COD claims: A late rejection can be disputed after the window
- **WHEN** a return was REJECTED 6 days ago and the return window of its completed order has closed
- **THEN** `can_escalate` is true, and false from the seventh day on
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: Cash refund: Reported cash can be disputed for 7 days
- **WHEN** the cash of a return is in SELLER_SAYS_PAID for 6 days, then for 8 days before the sweep ran
- **THEN** `can_escalate` is true, then false, and `GetReturnRequest` and `ListOrderReturns` give the same answer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/cod_claims_test.go` `TestReportedCashCanBeDisputed`

#### Scenario: Cash refund: Owed cash can be disputed 3 days after the approval
- **WHEN** a return was approved 2 days ago and the seller decided it at once, then 4 days ago, a third was approved 3 days ago and the system decided it just now, and another is APPROVED, not decided, for 4 days
- **THEN** `can_escalate` is false, then true, true for the third, and false for the return that is not decided
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: COD claims: Every status change restarts the clock
- **WHEN** a return is approved and then rejected
- **THEN** `status_changed_at` moves with each change
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestEveryMoveStampsTheTimeOfTheStatus`

#### Scenario: Cash refund: Cash by ruling cannot be disputed again
- **WHEN** the buyer reads a return whose cash is in SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED, and another buyer reads it
- **THEN** `can_escalate` is false, and the other buyer gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestListOrderReturns_Handler`

## MODIFIED Requirements

### Requirement: A shipped order completes by itself after the auto-complete window

When an order moves to SHIPPED, `order` SHALL set `shipped_at` to that time and `auto_complete_at` to `shipped_at` plus `AUTO_COMPLETE_AFTER` (default 168 hours). The lifecycle sweep SHALL move every SHIPPED order whose `auto_complete_at` is at or before now to COMPLETED by compare-and-set with actor system and `completed_by` SYSTEM, handling at most 100 orders per run, oldest `auto_complete_at` first. The sweep SHALL skip an order that has a return in status PENDING, or in status APPROVED when the order has a paid time (paid online), and SHALL complete it on the first run after no such return remains. An APPROVED return on a cash-on-delivery order (no paid time) SHALL NOT block the sweep. An order not yet at its `auto_complete_at` SHALL NOT be completed by the sweep. Every move to COMPLETED (buyer, seller or system) SHALL clear `auto_complete_at` in the same compare-and-set, so `auto_complete_at` is unset on an order that is not SHIPPED.

#### Scenario: Order receipt: Shipping stamps the auto-complete deadline
- **WHEN** the seller ships an order
- **THEN** the order reads SHIPPED with `shipped_at` set and `auto_complete_at` equal to `shipped_at` plus the configured window
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: Unconfirmed shipped order completes after the window
- **WHEN** a SHIPPED order passes its `auto_complete_at` with no confirm and the sweep runs
- **THEN** the order reads COMPLETED with `completed_at` set and no `auto_complete_at`, and `order.events` carries exactly one `OrderCompleted` for it with `completed_by` SYSTEM
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepCompletesUnconfirmedShippedOrder`; `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepAutoCompleteIdempotent`; `contexts/ordering/order/internal/app/auto_complete_window_test.go` `TestRunSweepCompletesAShippedOrderLeftPastTheConfiguredWindow`

#### Scenario: Order receipt: A shipped order inside its window is not completed
- **WHEN** the sweep runs while a SHIPPED order's `auto_complete_at` is still in the future
- **THEN** the order stays SHIPPED and no `OrderCompleted` exists for it
- **VERIFIED BY**: `order` `internal/order` `TestSweepDoesNotCompleteBeforeDeadline`

#### Scenario: Order receipt: An open return blocks auto-complete
- **WHEN** a SHIPPED order past its `auto_complete_at` has a return in PENDING, and the sweep runs
- **THEN** the order stays SHIPPED, and it moves to COMPLETED only on the first run after that return is REJECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepSkipsOrderWithOpenReturn`, `contexts/ordering/order/internal/store/sweep_queries_pg_test.go` `TestSweepQueries_Postgres`

#### Scenario: Order receipt: An approved unrefunded return blocks auto-complete
- **WHEN** a SHIPPED order that was paid online, past its `auto_complete_at`, has a return in APPROVED, and the sweep runs
- **THEN** the order stays SHIPPED, and it moves to COMPLETED on the first run after that return is REFUND_DECIDED
- **VERIFIED BY**: `order` `internal/order` `TestSweepSkipsOrderWithApprovedReturn`

#### Scenario: Order receipt: An approved return on a cash-on-delivery order does not block auto-complete
- **WHEN** a SHIPPED cash-on-delivery order (no paid time) past its `auto_complete_at` has a return in APPROVED, and the sweep runs
- **THEN** the order moves to COMPLETED with `completed_by` SYSTEM and the return still reads APPROVED
- **VERIFIED BY**: `order` `internal/order` `TestSweepCompletesCODOrderWithApprovedReturn`

#### Scenario: Order receipt: Seller completion clears the auto-complete deadline
- **WHEN** the seller moves a SHIPPED order to COMPLETED through `UpdateOrderStatus`
- **THEN** the stored order has `completed_at` set and `auto_complete_at` NULL, and the sweep never selects it
- **VERIFIED BY**: `order` `internal/store` `TestCompletionClearsAutoCompleteAt`

#### Scenario: Order receipt: A rejected return does not block auto-complete
- **WHEN** a SHIPPED order past its `auto_complete_at` has only a REJECTED return, and the sweep runs
- **THEN** the order moves to COMPLETED
- **VERIFIED BY**: `order` `internal/order` `TestSweepCompletesOrderWithRejectedReturn`

#### Scenario: Order receipt: Confirm racing the sweep completes once
- **WHEN** the buyer confirms receipt of a SHIPPED order at the same moment the sweep completes it
- **THEN** exactly one call wins, the loser gets `FAILED_PRECONDITION` or skips the row, and exactly one `OrderCompleted` is written for the order
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptRacesSweepOneCompletion`

#### Scenario: Order receipt: The sweep handles at most one batch per run
- **WHEN** 250 SHIPPED orders are past their `auto_complete_at` and the sweep runs once
- **THEN** exactly 100 orders become COMPLETED, oldest deadline first, and the remaining 150 are completed by the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestSweepAutoCompleteBatchBound`

#### Scenario: Order receipt: A repeated sweep changes nothing
- **WHEN** the sweep runs twice with no new deadlines in between
- **THEN** the second run completes no order and writes no outbox row
- **VERIFIED BY**: `order` `internal/order` `TestSweepAutoCompleteIdempotent`

### Requirement: A return the seller does not answer is approved by the system

When a return is created, `order` SHALL set its `auto_approve_at` to the creation time plus `RETURN_AUTO_APPROVE_AFTER` (default 72 hours). The lifecycle sweep SHALL move every PENDING return whose `auto_approve_at` is at or before now to APPROVED through the `TransitionReturn` compare-and-set with actor system, at most 100 per run, oldest first. This pass SHALL NOT approve a return that is REJECTED, APPROVED or REFUND_DECIDED, and SHALL NOT write a refund or a `ReturnRefunded` row. An approved return is then answered by the seller or an admin through `DecideReturn`, or refunded by the later refund pass at its own deadline (`return-refund-settlement`). The system actor SHALL NOT be reachable through any RPC.

#### Scenario: Order receipt: Unanswered return is approved after the window
- **WHEN** a return stays PENDING past its `auto_approve_at` and the auto-approve pass runs
- **THEN** the return reads APPROVED and `order.events` carries no `ReturnRefunded` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestAutoApproveUnansweredReturn`

#### Scenario: Order receipt: A return inside its answer window is not approved
- **WHEN** the sweep runs while a PENDING return's `auto_approve_at` is in the future
- **THEN** the return stays PENDING
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBeforeDeadlineNoOp`

#### Scenario: Order receipt: Rejected return is never auto-approved
- **WHEN** the seller rejects a return and its `auto_approve_at` then passes and the sweep runs
- **THEN** the return still reads REJECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestAutoApproveSkipsRejected`

#### Scenario: Order receipt: Approved return is not touched by the sweep
- **WHEN** the seller approves a return and the auto-approve pass runs after `auto_approve_at`
- **THEN** the return still reads APPROVED, its `updated_at` is unchanged, and the pass reports zero approvals
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveSkipsApproved`

#### Scenario: Order receipt: Seller answer racing the auto-approve produces one transition
- **WHEN** the seller rejects a return at the same moment the sweep approves it
- **THEN** exactly one transition is applied (the return reads REJECTED or APPROVED, never both) and the loser gets `FAILED_PRECONDITION` or skips the row
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveRacesSellerAnswerOneTransition`

#### Scenario: Order receipt: Auto-approved return is refunded through the existing path
- **WHEN** the seller moves an auto-approved return to REFUND_DECIDED
- **THEN** the return reads REFUND_DECIDED and `order.events` carries exactly one `ReturnRefunded` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepApprovesAReturnLeftUnansweredPastTheWindow`, `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: A caller cannot request the system approve
- **WHEN** a buyer calls `DecideReturn` to approve their PENDING return
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: The auto-approve pass handles at most one batch per run
- **WHEN** 250 PENDING returns are past `auto_approve_at` and the sweep runs once
- **THEN** exactly 100 returns become APPROVED, oldest first, and the rest follow in the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBatchBound`

### Requirement: An order says once when it can no longer be returned

The lifecycle sweep SHALL write one `OrderReturnsClosed` to the outbox and set `orders.returns_closed_at` in one transaction for each order that is COMPLETED, whose `return_window_ends_at` has passed and that has no open return. A return SHALL be open while it is PENDING or APPROVED, for 7 days after it was REJECTED, and while its cash is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED (`cash-refund-claims`). The sweep SHALL lock the order and then read the returns and the undos in a second statement. Orders that were completed before this change SHALL be handled the same way. The event key SHALL be the order id and the event id `order-returns-closed:<order id>`.

#### Scenario: Returns closed: Which orders
- **WHEN** the sweep runs over orders that are paid, shipped, completed in their window, and completed after it with a return that is pending, approved, decided with the cash owed, reported or ruled, rejected yesterday, rejected 8 days ago, decided and paid online, or decided with the cash settled
- **THEN** only the last three and the ones without a return get the event
- **VERIFIED BY**: `contexts/ordering/order/internal/order/returns_closed_test.go` `TestTheSweepClosesOnlyOrdersWithoutAnOpenReturn`

#### Scenario: Returns closed: Once
- **WHEN** the sweep runs twice and on two replicas at the same time
- **THEN** each order has exactly one event
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestAnOrderIsClosedOnce`

#### Scenario: Returns closed: A request at the same moment
- **WHEN** 20 return requests and the sweep run at the same time on orders at the end of their window
- **THEN** no order has both an open return and the event
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestAReturnAndTheSweepNeverBothWin`

#### Scenario: Returns closed: An index serves the sweep
- **WHEN** the query of the sweep is explained with 10000 closed orders
- **THEN** it uses `orders_returns_unclosed_idx`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheSweepUsesItsIndex`

## REMOVED Requirements

### Requirement: Every OrderReturn read carries a server-computed can_escalate

**Reason**: The clock of a cash return starts with the decision and with the report, and no longer with the approval.

**Migration**: replaced by the requirement "can_escalate says whether the buyer can dispute a return" of this change.
