## MODIFIED Requirements

### Requirement: Every OrderReturn read carries a server-computed can_escalate

`CreateReturnRequest`, `GetReturnRequest`, `UpdateReturnStatus` and `ListOrderReturns` SHALL set `OrderReturn.can_escalate` to true only in these cases: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection is less than 7 days old; the return is SETTLED_OUTSIDE for less than 7 days; the return is APPROVED for 3 days or more and its order was never paid online. In every other case it SHALL be false. The age SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets. It SHALL be computed from the order at the time of the read, never stored, and any value sent by a client SHALL be ignored.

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
- **WHEN** the buyer reads a PENDING, an APPROVED and a REFUNDED return on a SHIPPED order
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

#### Scenario: COD claims: A settlement outside the system can be disputed for 7 days
- **WHEN** a return is SETTLED_OUTSIDE for 6 days, then for 8 days
- **THEN** `can_escalate` is true, then false, and `GetReturnRequest` and `ListOrderReturns` give the same answer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/cod_claims_test.go` `TestAFreshSettlementOutsideCanBeDisputed`

#### Scenario: COD claims: An approved cash return left open can be disputed after 3 days
- **WHEN** a return of an order never paid online is APPROVED for 2 days, then for 4 days, and one of an order paid online for 4 days
- **THEN** `can_escalate` is false, then true, and false for the order paid online
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: COD claims: Every status change restarts the clock
- **WHEN** a return is approved, rejected and approved again
- **THEN** `status_changed_at` moves with each change
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestEveryMoveStampsTheTimeOfTheStatus`
