## MODIFIED Requirements

### Requirement: Staff end a hold for which no dispute exists

`OrderService.CloseDisputeHold` SHALL be open to a principal of type user with `dispute.decide` only. It SHALL close a hold that no dispute has confirmed and that was opened 24 hours ago or more, with a reason code and a note of at most 500 characters that OTHER requires, audited first as `return.dispute_hold_close` with the return as the target and exactly `order_id`, `dispute_id` and `reason` as metadata. Every other hold, and a return without one, SHALL fail with `FAILED_PRECONDITION`, reason `DISPUTE_HOLD_NOT_CLOSABLE`; an unknown return with `NOT_FOUND`. It SHALL write no event. CLOSE_DISPUTE_HOLD SHALL be offered exactly when the call is accepted.

#### Scenario: Dispute hold: Staff close a hold without a dispute

- **WHEN** a member with `dispute.decide` closes an unconfirmed hold that is 24 hours old, one of 23 hours, a confirmed one of 30 days, and a return without a hold
- **THEN** the first is closed with the note, and the others fail with `DISPUTE_HOLD_NOT_CLOSABLE` and keep their state
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestStaffCloseAHoldWithoutADispute`

#### Scenario: Dispute hold: The close is audited first

- **WHEN** the close is asked for, then once while `audit` is down, then with a blank note and with one of 501 characters
- **THEN** the first has one audit entry without the note, the second is `UNAVAILABLE`, the last two are `INVALID_ARGUMENT`, and the last three leave the hold open
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestTheCloseOfAHoldIsAuditedFirst`

#### Scenario: Dispute hold: Nobody else closes it

- **WHEN** a visitor, the buyer, the seller, a member with `dispute.view` and `return.decide`, and a service with `dispute.decide` call it
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_test.go` `TestNobodyElseClosesAHold`
