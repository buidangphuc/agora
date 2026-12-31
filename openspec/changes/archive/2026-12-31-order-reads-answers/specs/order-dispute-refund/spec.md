## MODIFIED Requirements

### Requirement: A ruling for the buyer decides the refund of the return

The `order` dispute consumer SHALL, on a `DisputeResolved` event with `status=RESOLVED`, `ruling=BUYER_FAVOUR` and a non-empty `return_id`, decide the refund of a PENDING, APPROVED or REJECTED return in one transaction: status `REFUND_DECIDED`, the undo with actor DISPUTE, and the events of `undo-record`. For an order without `paid_at` (cash on delivery) the cash SHALL start in SELLER_OWES_RULED. A return of a CANCELLED order SHALL NOT be refunded, because the cancel gave everything back; the consumer SHALL acknowledge the event with one WARN line, without an audit call and without a change. A return whose refund is decided already is closed: the consumer SHALL acknowledge the event without an audit call and without a change. The refund amount SHALL be the return's stored `refund_amount`, cut to what is left; no amount is read from the event.

#### Scenario: Dispute refund: Rejected return of an online-paid order is refunded
- **WHEN** a `DisputeResolved` event (RESOLVED, BUYER_FAVOUR) names a REJECTED return of a Paid-online order whose remaining returnable amount covers the return
- **THEN** the return ends REFUND_DECIDED and exactly one `UndoDecided` outbox row exists for it with the return's stored refund amount as its asked value
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourRejectedReturnRefunded`

#### Scenario: Dispute refund: Pending escalated return of an online-paid order is refunded
- **WHEN** a BUYER_FAVOUR event names a PENDING return of a Paid-online order
- **THEN** the return ends REFUND_DECIDED and exactly one `UndoDecided` outbox row exists for it
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourPendingReturnRefunded`

#### Scenario: Dispute refund: Already approved return is refunded without a second approval
- **WHEN** a BUYER_FAVOUR event names an APPROVED return of a Paid-online order
- **THEN** the return ends REFUND_DECIDED with one `UndoDecided` outbox row and no PENDING or REJECTED transition is attempted
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourApprovedReturnRefunded`

#### Scenario: Dispute refund: The cash of a ruled return is owed by ruling
- **WHEN** a BUYER_FAVOUR event names a PENDING, an APPROVED and a REJECTED return of an order with no `paid_at`
- **THEN** each return ends REFUND_DECIDED with `money_state` SELLER_OWES_RULED, never in SELLER_OWES, and one `UndoDecided` with the channel SELLER_CASH exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeBuyerFavourCashIsOwedByRuling`

#### Scenario: Dispute refund: Return already refunded is left unchanged
- **WHEN** a BUYER_FAVOUR event names a return that is already REFUND_DECIDED
- **THEN** the event is acknowledged, the return stays REFUND_DECIDED, the outbox still holds exactly one `UndoDecided` row and zero audit calls are made
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourAlreadyRefundedNoop`

#### Scenario: Dispute refund: Ruling reaches the refund end to end
- **WHEN** an admin resolves a dispute linked to a REJECTED return of a Paid-online order with ruling BUYER_FAVOUR through the gateway
- **THEN** within 15 s the buyer's `GetReturnRequest` shows REFUND_DECIDED and the order's payment shows one refund of the return amount
- **VERIFIED BY**: e2e `features/order/dispute_refund.feature` "Dispute refund: Ruling reaches the refund end to end"

#### Scenario: Return endings: A ruling on a return settled outside changes nothing
- **WHEN** a BUYER_FAVOUR event names a cash return that is REFUND_DECIDED, with its cash in SELLER_OWES or SELLER_SAYS_PAID
- **THEN** the event is acknowledged and recorded as processed, the cash keeps its state, and zero transitions, audit calls and outbox rows are made
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeBuyerFavourDecidedCashNoop`

#### Scenario: Dispute refund: A ruling for the seller changes nothing
- **WHEN** a `DisputeResolved` event with SELLER_FAVOUR, one that is not RESOLVED, and one without a `return_id` arrive
- **THEN** each is acknowledged, no permission of a user is involved, and no return, undo or audit entry is written
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingForTheSellerChangesNothing`

#### Scenario: Dispute refund: A ruling on a cancelled order changes nothing

- **WHEN** BUYER_FAVOUR events name a PENDING, an APPROVED and a REJECTED return of cancelled orders, followed by one of a completed order
- **THEN** the first three are acknowledged and recorded as processed without an audit call, an undo or a dead letter, and the fourth is refunded
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingOnACancelledOrderChangesNothing`
