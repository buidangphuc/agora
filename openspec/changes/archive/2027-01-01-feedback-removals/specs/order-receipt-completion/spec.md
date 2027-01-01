## ADDED Requirements

### Requirement: One rule says whether the buyer can dispute a return

`CreateReturnRequest`, `GetReturnRequest`, `DecideReturn` and the cash RPCs SHALL set `OrderReturn.can_escalate` to true only in these cases: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection is less than 7 days old; its cash is in SELLER_OWES and the return was approved 3 days ago or more; its cash is in SELLER_SAYS_PAID for less than 7 days. In every other case it SHALL be false. The age of a rejection SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets, the age of an approval from the same column before the decision, stored on the undo, and the age of a report of cash from the undo. It SHALL be computed from the order at the time of the read, never stored, and any value sent by a client SHALL be ignored. `ListOrderUndos` SHALL offer the buyer DISPUTE by the same rule.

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

#### Scenario: Order receipt: The list offers a dispute per return
- **WHEN** an order has one REJECTED and one PENDING return and the buyer calls `ListOrderUndos` and `GetReturnRequest` for each
- **THEN** the REJECTED return allows DISPUTE and reads `can_escalate` true, and the PENDING one does not allow it and reads false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestTheListOffersADisputePerReturn`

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
- **THEN** `can_escalate` is true, then false, and `ListOrderUndos` offers DISPUTE in the first case only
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
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`

## REMOVED Requirements

### Requirement: can_escalate says whether the buyer can dispute a return

**Reason**: It names `ListOrderReturns`, which is gone.

**Migration**: "One rule says whether the buyer can dispute a return" keeps the rule and its scenarios, for `can_escalate` and for the action DISPUTE of `ListOrderUndos`.
