## MODIFIED Requirements

### Requirement: A return the seller does not answer is approved by the system

When a return is created, `order` SHALL set its `auto_approve_at` to the creation time plus `RETURN_AUTO_APPROVE_AFTER` (default 72 hours). The lifecycle sweep SHALL move every PENDING return whose `auto_approve_at` is at or before now to APPROVED through the `TransitionReturn` compare-and-set with actor system, at most 100 per run, oldest first. This pass SHALL NOT approve a return that is REJECTED, APPROVED, REFUNDED or SETTLED_OUTSIDE, and SHALL NOT write a refund or a `ReturnRefunded` row. An approved return is then answered by the seller or an admin through `UpdateReturnStatus`, or refunded by the later refund pass at its own deadline (`return-refund-settlement`). The system actor SHALL NOT be reachable through any RPC.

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
- **WHEN** the seller moves an auto-approved return to REFUNDED
- **THEN** the return reads REFUNDED and `order.events` carries exactly one `ReturnRefunded` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepApprovesAReturnLeftUnansweredPastTheWindow`, `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: A caller cannot request the system approve
- **WHEN** a buyer calls `UpdateReturnStatus` to APPROVED on their PENDING return
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: The auto-approve pass handles at most one batch per run
- **WHEN** 250 PENDING returns are past `auto_approve_at` and the sweep runs once
- **THEN** exactly 100 returns become APPROVED, oldest first, and the rest follow in the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBatchBound`

### Requirement: Lifecycle durations are env config, validated at startup

`order` SHALL read `AUTO_COMPLETE_AFTER` (default 168h), `RETURN_WINDOW` (default 360h), `RETURN_AUTO_APPROVE_AFTER` (default 72h), `RETURN_AUTO_REFUND_AFTER` (default 72h) and `SHIP_BY_AFTER` (default 48h) as Go durations at startup. A value that does not parse or is not positive SHALL stop startup with an error naming the variable. A stamped deadline SHALL be computed from the value in force at the moment of the stamp and SHALL NOT be recomputed.

#### Scenario: Order receipt: Defaults apply when nothing is set
- **WHEN** `order` starts with none of the five variables set
- **THEN** the settings read 168h, 360h, 72h, 72h and 48h
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationDefaults`

#### Scenario: Order receipt: A malformed duration stops startup
- **WHEN** `order` starts with `RETURN_WINDOW=abc`
- **THEN** startup fails with an error naming `RETURN_WINDOW`
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationMalformedRejected`

#### Scenario: Order receipt: A zero or negative duration stops startup
- **WHEN** `order` starts with `AUTO_COMPLETE_AFTER=0s`, then with `SHIP_BY_AFTER=-1h`
- **THEN** each start fails with an error naming the variable
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationNonPositiveRejected`

#### Scenario: Return endings: An unusable refund delay stops startup
- **WHEN** `order` starts with `RETURN_AUTO_REFUND_AFTER=abc`, then with `RETURN_AUTO_REFUND_AFTER=0s`
- **THEN** each start fails with an error naming `RETURN_AUTO_REFUND_AFTER`
- **VERIFIED BY**: `contexts/ordering/order/internal/config/config_test.go` `TestLifecycleDurationMalformedRejected`, `contexts/ordering/order/internal/config/config_test.go` `TestLifecycleDurationNonPositiveRejected`
