## MODIFIED Requirements

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final. A return of a CANCELLED order SHALL NOT be approved or refunded, with the same reason, because the cancel gave everything back. A cancel closes the PENDING and APPROVED claims, so they cannot be rejected either.

#### Scenario: Undo record: One call for both ways of paying

- **WHEN** the seller approves and then refunds a return of an order paid online and one of a cash-on-delivery order
- **THEN** both read `REFUND_DECIDED`, the second with `money_state` SELLER_OWES
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestDecideReturnIsOneCallForBothWaysOfPaying`

#### Scenario: Undo record: A decision out of order is refused

- **WHEN** the seller refunds a PENDING or a REJECTED return, approves a decided one, or sends no decision
- **THEN** the first three fail with `RETURN_STATUS_NOT_ALLOWED`, the last with `INVALID_ARGUMENT`, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestADecisionOutOfOrderIsRefused`

#### Scenario: Undo record: Only the seller and staff decide

- **WHEN** a visitor, the buyer, another seller, a member of staff without `return.decide` and a service call `DecideReturn`
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and the return keeps its status
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`

#### Scenario: Undo record: A cancelled order takes no more returns

- **WHEN** an order with a PENDING and an APPROVED return is CANCELLED, and the seller and staff approve the first, refund the second and reject both
- **THEN** approving, refunding and rejecting fail with `RETURN_STATUS_NOT_ALLOWED` and no undo is written for a claim
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelledOrderTakesNoMoreReturns`

#### Scenario: Undo record: A cancel and a decision at once

- **WHEN** the cancel of an order and the refund of its approved return run at the same time, 20 times
- **THEN** the undos of each order take its value once, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelAndADecisionAtOnce`

### Requirement: Every change of a claim and of its cash is said once

`order` SHALL write one `ReturnChanged` in the transaction that gives a return a status: PENDING with its request, APPROVED, REJECTED, REFUND_DECIDED and CLOSED, with the previous status and who did it. It SHALL write one `UndoProgressed` in the transaction that moves the cash of an undo, with the previous state, the cash and the xu. The event ids SHALL be `return-changed:<return_id>:<status>` and `undo-progressed:<undo_id>:<money_state>`. For a decision, `UndoDecided` SHALL come before `ReturnChanged`. A cancel SHALL close each PENDING or APPROVED claim of its order with the actor of the cancel, and that `ReturnChanged` SHALL come before the `UndoDecided` of the cancel. A change that is refused or already made SHALL write none.

#### Scenario: Undo record: A return tells its way

- **WHEN** a return is requested by its buyer, approved by the sweep and decided by staff, another is rejected by the seller, and each of these calls comes twice
- **THEN** the outbox holds one `ReturnChanged` per status with the actors BUYER, SYSTEM, STAFF and SELLER, and `UndoDecided` before the one of REFUND_DECIDED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAReturnTellsEachStatusOnce`

#### Scenario: Undo record: The cash tells its way

- **WHEN** the cash of one undo is reported and confirmed, of another reported and ended by the sweep, and of a third closed by staff
- **THEN** each move wrote one `UndoProgressed` with the previous state, the cash and the xu, and a refused report wrote none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestEachMoveOfTheCashIsToldOnce`

#### Scenario: Undo record: A cancel closes the open claims

- **WHEN** an order with a pending, an approved, a rejected and a decided claim is cancelled
- **THEN** the two open claims read CLOSED with one `ReturnChanged` each before the undo, the other two keep their status and nothing changes a closed claim afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACancelClosesTheOpenClaims`; `contexts/ordering/order/internal/app/wiring_test.go` `TestAClosedClaimIsAnnouncedByTheRunningService`
