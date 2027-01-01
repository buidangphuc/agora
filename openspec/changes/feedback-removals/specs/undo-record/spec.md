## MODIFIED Requirements

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final. A return of a CANCELLED order SHALL NOT be approved or refunded, with the same reason, because the cancel gave everything back. A cancel closes the PENDING and APPROVED claims, so they cannot be rejected either.

#### Scenario: Undo record: One call for both ways of paying

- **WHEN** the seller approves and then refunds a return of an order paid online and one of a cash-on-delivery order
- **THEN** both read `REFUND_DECIDED`, and the undo of the second is in SELLER_OWES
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
