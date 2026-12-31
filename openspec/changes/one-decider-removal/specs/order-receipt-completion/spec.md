## MODIFIED Requirements

### Requirement: Returns are accepted only inside the return window

`CreateReturnRequest` SHALL accept a return only when the order is SHIPPED, or COMPLETED with now before `return_window_ends_at`. An order in PENDING, PAID or CANCELLED SHALL get `FAILED_PRECONDITION` ("order cannot be returned in its current status"). A COMPLETED order at or after `return_window_ends_at` SHALL get `FAILED_PRECONDITION` with the message "return window closed". The store SHALL check status, window and the mark of `OrderReturnsClosed` again under the lock of the order; an order with the mark SHALL be refused with "return window closed". One window applies to every category. The cap rules (`CreateReturnCapped`: refund amount within the order total minus the non-rejected returns) and buyer ownership SHALL stay as they are. A created return SHALL write one `ReturnChanged` outbox row with the status PENDING in the same transaction as the insert, keyed by the order id, with the event id `return-changed:<return id>:pending`, carrying the return id, order id, buyer id, seller id, the stored amounts, the reason code and the creation time. A refused request SHALL write no row.

#### Scenario: Order receipt: Return on a shipped order is accepted and announced
- **WHEN** the buyer creates a return of 200000 on their SHIPPED order
- **THEN** the return reads PENDING and `order.events` carries exactly one `ReturnChanged` with the status PENDING for it with the buyer, the seller and `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestBuildReturnChangedOutboxRow`; `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order receipt: Return inside the window after completion is accepted
- **WHEN** the buyer creates a return on a COMPLETED order before its `return_window_ends_at`
- **THEN** the return is created PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnInsideWindowAfterCompletionAccepted`

#### Scenario: Order receipt: Return after the window closes is refused
- **WHEN** the buyer creates a return on a COMPLETED order after its `return_window_ends_at`
- **THEN** the call fails with `FAILED_PRECONDITION` and the message "return window closed", no return exists and no `ReturnChanged` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestWindowClosedIsFailedPrecondition`

#### Scenario: Order receipt: Return at the exact window end is refused
- **WHEN** a return is created at the instant equal to `return_window_ends_at`
- **THEN** the call fails with "return window closed"
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnAtWindowEndRefused`

#### Scenario: Order receipt: Return on a paid unshipped order is refused
- **WHEN** the buyer creates a return on their PAID order
- **THEN** the call fails with `FAILED_PRECONDITION` and no return exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnPaidUnshippedRefused`

#### Scenario: Order receipt: Return on a pending or cancelled order is refused
- **WHEN** the buyer creates a return on their PENDING order, then on a CANCELLED order
- **THEN** each call fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnPendingOrCancelledRefused`

#### Scenario: Order receipt: Another buyer cannot return the order
- **WHEN** a buyer who does not own the order creates a return on it
- **THEN** the call fails with `PERMISSION_DENIED` and no `ReturnChanged` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnOtherBuyerDenied`

#### Scenario: Order receipt: Return above the cap is still refused
- **WHEN** the buyer creates a return whose amount exceeds the order total minus the non-rejected returns
- **THEN** the call fails with `INVALID_ARGUMENT` and no `ReturnChanged` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnCapStillEnforced`

### Requirement: A return the seller does not answer is approved by the system

When a return is created, `order` SHALL set its `auto_approve_at` to the creation time plus `RETURN_AUTO_APPROVE_AFTER` (default 72 hours). The lifecycle sweep SHALL move every PENDING return whose `auto_approve_at` is at or before now to APPROVED through the `TransitionReturn` compare-and-set with actor system, at most 100 per run, oldest first. This pass SHALL NOT approve a return that is REJECTED, APPROVED or REFUND_DECIDED, and SHALL NOT write an undo or an `UndoDecided` row. An approved return is then answered by the seller or an admin through `DecideReturn`, or refunded by the later refund pass at its own deadline (`return-refund-settlement`). The system actor SHALL NOT be reachable through any RPC.

#### Scenario: Order receipt: Unanswered return is approved after the window
- **WHEN** a return stays PENDING past its `auto_approve_at` and the auto-approve pass runs
- **THEN** the return reads APPROVED and `order.events` carries no `UndoDecided` for it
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
- **THEN** the return reads REFUND_DECIDED and `order.events` carries exactly one `UndoDecided` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepApprovesAReturnLeftUnansweredPastTheWindow`, `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: A caller cannot request the system approve
- **WHEN** a buyer calls `DecideReturn` to approve their PENDING return
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: The auto-approve pass handles at most one batch per run
- **WHEN** 250 PENDING returns are past `auto_approve_at` and the sweep runs once
- **THEN** exactly 100 returns become APPROVED, oldest first, and the rest follow in the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBatchBound`
