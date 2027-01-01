## REMOVED Requirements

### Requirement: One rule says whether the buyer can dispute a return

**Reason**: It defines `OrderReturn.can_escalate`, which goes.

**Migration**: "One rule offers a dispute and accepts it" keeps the rule and its scenarios for the action DISPUTE and the hold. The scenario about a value sent by a client goes with the field.

## ADDED Requirements

### Requirement: One rule offers a dispute and accepts it

`ListOrderUndos` SHALL offer the buyer the action DISPUTE, and `OpenDisputeHold` SHALL accept a dispute, by one rule: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection is less than 7 days old; its cash is in SELLER_OWES and the return was approved 3 days ago or more; its cash is in SELLER_SAYS_PAID for less than 7 days. In every other case there SHALL be no dispute, and also while a confirmed hold is open, for a released or cancelled order, for a rejection for which a ruling could give nothing, and for a rejection or a report of cash that was disputed already and ended by a ruling or a rejected dispute. Cash that is still owed after a rejected dispute SHALL be disputable again 3 days after its end (`dispute-holds`). Time that a closed hold gave back SHALL be added. A hold that was not announced SHALL be taken over by a new try; in the minute after a try this is the one call that is accepted and not offered. The age of a rejection SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets, the age of an approval from the same column before the decision, stored on the undo, and the age of a report of cash from the undo. The rule SHALL be computed from the order at the time of the call and never stored. `OrderReturn` SHALL NOT carry it.

#### Scenario: Order receipt: A rejected return on a shipped order can escalate
- **WHEN** the seller rejects a return on a SHIPPED order and the buyer reads it with `ListOrderUndos`
- **THEN** the return is in RETURN_REJECTED and allows DISPUTE
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`

#### Scenario: Order receipt: A rejected return inside the window after completion can escalate
- **WHEN** the order is COMPLETED, the window is open, and the buyer reads its REJECTED return
- **THEN** DISPUTE is allowed
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateRejectedInsideWindow`

#### Scenario: Order receipt: A rejected return cannot escalate after the window closes
- **WHEN** the order is COMPLETED, its `return_window_ends_at` has passed, the rejection is 7 days old, and the buyer reads its REJECTED return
- **THEN** DISPUTE is not allowed
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateFalseAfterWindowCloses`

#### Scenario: Order receipt: A return that is not rejected cannot escalate
- **WHEN** the buyer reads a PENDING, an APPROVED and a REFUND_DECIDED return on a SHIPPED order
- **THEN** none of them allows DISPUTE
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateFalseUnlessRejected`

#### Scenario: Order receipt: The list offers a dispute per return
- **WHEN** an order has one REJECTED and one PENDING return and the buyer calls `ListOrderUndos`
- **THEN** the REJECTED return allows DISPUTE and the PENDING one does not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestTheListOffersADisputePerReturn`

#### Scenario: COD claims: A late rejection can be disputed after the window
- **WHEN** a return was REJECTED 6 days ago and the return window of its completed order has closed
- **THEN** a dispute is allowed, and no longer from the seventh day on
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: Cash refund: Reported cash can be disputed for 7 days
- **WHEN** the cash of a return is in SELLER_SAYS_PAID for 6 days, then for 8 days before the sweep ran
- **THEN** `ListOrderUndos` offers DISPUTE in the first case only
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/cod_claims_test.go` `TestReportedCashCanBeDisputed`

#### Scenario: Cash refund: Owed cash can be disputed 3 days after the approval
- **WHEN** a return was approved 2 days ago and the seller decided it at once, then 4 days ago, a third was approved 3 days ago and the system decided it just now, and another is APPROVED, not decided, for 4 days
- **THEN** a dispute is refused, then allowed, allowed for the third, and refused for the return that is not decided
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: COD claims: Every status change restarts the clock
- **WHEN** a return is approved and then rejected
- **THEN** `status_changed_at` moves with each change
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestEveryMoveStampsTheTimeOfTheStatus`

#### Scenario: Cash refund: Cash by ruling cannot be disputed again
- **WHEN** the buyer reads a return whose cash is in SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED, and another buyer reads it
- **THEN** DISPUTE is not allowed, and the other buyer gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`
