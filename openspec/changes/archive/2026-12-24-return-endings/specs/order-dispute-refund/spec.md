## MODIFIED Requirements

### Requirement: A buyer-favour dispute ruling refunds the return

The `order` dispute consumer SHALL, on a `DisputeResolved` event with `status=RESOLVED`, `ruling=BUYER_FAVOUR` and a non-empty `return_id`, move the return to APPROVED (from PENDING or REJECTED; an APPROVED return is left as it is) and, when the return's order has `paid_at` set, move it on from APPROVED to REFUNDED with the existing compare-and-set that writes one `ReturnRefunded` outbox row. For an order without `paid_at` (cash on delivery) the consumer SHALL stop at APPROVED. A return that is already REFUNDED or SETTLED_OUTSIDE is closed: the consumer SHALL acknowledge the event without an audit call and without a change. The refund amount SHALL be the return's stored `refund_amount`; no amount is read from the event.

#### Scenario: Dispute refund: Rejected return of an online-paid order is refunded
- **WHEN** a `DisputeResolved` event (RESOLVED, BUYER_FAVOUR) names a REJECTED return of a Paid-online order whose remaining returnable amount covers the return
- **THEN** the return ends REFUNDED and exactly one `ReturnRefunded` outbox row exists for it carrying the return's stored refund amount
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourRejectedReturnRefunded`

#### Scenario: Dispute refund: Pending escalated return of an online-paid order is refunded
- **WHEN** a BUYER_FAVOUR event names a PENDING return of a Paid-online order
- **THEN** the return ends REFUNDED and exactly one `ReturnRefunded` outbox row exists for it
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourPendingReturnRefunded`

#### Scenario: Dispute refund: Already approved return is refunded without a second approval
- **WHEN** a BUYER_FAVOUR event names an APPROVED return of a Paid-online order
- **THEN** the return ends REFUNDED with one `ReturnRefunded` outbox row and no PENDING or REJECTED transition is attempted
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourApprovedReturnRefunded`

#### Scenario: Dispute refund: Cash-on-delivery return stops at approved
- **WHEN** a BUYER_FAVOUR event names a REJECTED return of an order with no `paid_at`
- **THEN** the return ends APPROVED and zero `ReturnRefunded` outbox rows exist for it
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourCODStopsAtApproved`

#### Scenario: Dispute refund: Return already refunded is left unchanged
- **WHEN** a BUYER_FAVOUR event names a return that is already REFUNDED
- **THEN** the event is acknowledged, the return stays REFUNDED, the outbox still holds exactly one `ReturnRefunded` row and zero audit calls are made
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourAlreadyRefundedNoop`

#### Scenario: Dispute refund: Ruling reaches the refund end to end
- **WHEN** an admin resolves a dispute linked to a REJECTED return of a Paid-online order with ruling BUYER_FAVOUR through the gateway
- **THEN** within 15 s the buyer's `GetReturnRequest` shows REFUNDED and the order's payment shows one refund of the return amount
- **VERIFIED BY**: e2e `features/order/dispute_refund.feature` "Dispute refund: Ruling reaches the refund end to end"

#### Scenario: Return endings: A ruling on a return settled outside changes nothing
- **WHEN** a BUYER_FAVOUR event names a return that is SETTLED_OUTSIDE
- **THEN** the event is acknowledged and recorded as processed, the return stays SETTLED_OUTSIDE, and zero transitions, audit calls and outbox rows are made
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeBuyerFavourSettledOutsideNoop`
