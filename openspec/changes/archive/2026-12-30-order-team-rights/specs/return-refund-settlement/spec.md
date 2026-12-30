## MODIFIED Requirements

### Requirement: A cash-on-delivery return is closed as refunded outside the system

The seller of the order or a member of staff with `return.decide` SHALL be able to move an `APPROVED` return to `SETTLED_OUTSIDE` with
`UpdateReturnStatus` when the order was never paid online. This records the claim that the buyer was refunded outside the
system. It SHALL be final, SHALL write no `ReturnRefunded` and no money entry, SHALL write one `ReturnSettledOutside` fact (return, order, buyer, seller, refund amount, time) to `order.events` in the same transaction, and SHALL keep counting against the order's
returnable remainder. For an order paid online the move SHALL fail with `FAILED_PRECONDITION` and reason
`RETURN_STATUS_NOT_ALLOWED`, and the return SHALL keep its status. An admin's move SHALL be audited like every admin return
change. The status SHALL be `RETURN_STATUS_SETTLED_OUTSIDE = 5` and the deadline `OrderReturn.auto_refund_at = 11`.

#### Scenario: Return endings: The seller closes an approved cash-on-delivery return

- **WHEN** the seller moves the `APPROVED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the return reads `SETTLED_OUTSIDE`, no `ReturnRefunded` row exists, and every later status change fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: A return paid online cannot be closed as refunded outside

- **WHEN** the seller moves the `APPROVED` return of an online-paid order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return stays `APPROVED` with its refund deadline
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`, `contexts/ordering/order/internal/store/return_endings_test.go` `TestReturnEndingMatchesHowTheOrderWasPaid`

#### Scenario: Return endings: Only an approved return can be closed as refunded outside

- **WHEN** the seller moves a `PENDING` or a `REJECTED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `FAILED_PRECONDITION` and the return keeps its status
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: The buyer cannot close their own return

- **WHEN** the buyer moves the `APPROVED` return of their cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays `APPROVED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestSettledOutside_Handler`

#### Scenario: Return endings: An admin closing a return is audited once

- **WHEN** an admin with `return.decide` moves the `APPROVED` return of a cash-on-delivery order to `SETTLED_OUTSIDE`
- **THEN** one `return.admin_status_update` audit event with `to_status` `RETURN_STATUS_SETTLED_OUTSIDE` is written before the change
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_endings_test.go` `TestAdminSettledOutsideIsAuditedOnce`

#### Scenario: Return endings: The new status and field keep fixed numbers

- **WHEN** the descriptor test reads `ReturnStatus` and `OrderReturn`
- **THEN** `RETURN_STATUS_SETTLED_OUTSIDE` is 5, `auto_refund_at` is field 11 of type Timestamp, and every earlier value and field is unchanged
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_EnumsHaveFixedNamesAndNumbers`, `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_ReturnAndEventAdditionsAreFixed`

#### Scenario: COD claims: A settlement outside is announced once
- **WHEN** two callers move the same `APPROVED` cash return to `SETTLED_OUTSIDE` at the same time
- **THEN** one wins, one `ReturnSettledOutside` row exists, and the loser wrote nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestASettlementOutsideIsAnnouncedOnce`, `contexts/ordering/order/internal/events/envelope_test.go` `TestSettledOutsideEnvelopeMatchesContract`

#### Scenario: COD claims: A settlement outside moves no money
- **WHEN** payment and analytics consume a `ReturnSettledOutside` event
- **THEN** neither changes anything
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settled_outside_test.go` `TestASettlementOutsideMovesNoMoney`, `contexts/analytics/analytics/internal/events/settled_outside_test.go` `TestASettlementOutsideIsNoOrderFact`
