## ADDED Requirements

### Requirement: A ruling on a rejected return gives what is left

A ruling for the buyer on a REJECTED return SHALL be decided in a transaction that locks the order row. It SHALL give the stored `refund_amount` of the return, cut to the remainder of the order (`return-refund-settlement`), goods first, and the undo SHALL keep the stored amount as its asked value. It SHALL be refused only when the remainder is 0. The return SHALL then stay REJECTED and the consumer SHALL fail the event with `ErrPermanent`, log return id, dispute id and reason, and route the record to the DLQ.

#### Scenario: Dispute refund: Rejected return that still fits is refunded
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 600000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of 400000
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnFitsBoundary`

#### Scenario: Dispute refund: Rejected return that no longer fits gets the rest
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 700000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of the value 300000 and the asked value 400000, and the other returns can still be decided in full
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnIsCutToTheRemainder`

#### Scenario: Goodwill: A small refund does not stop a ruling
- **GIVEN** an online order and a completed cash order, each of 392000 dong and 37000 xu, whose returns of 429000 were rejected and disputed
- **WHEN** the seller asks to give 1 of the goods of each back and staff then rule for the buyer
- **THEN** the online refund is accepted and its ruling gives 428999 with 391999 dong, the cash refund fails with `REFUND_ABOVE_REST` and its ruling gives 429000 with 392000 dong owed by ruling, both give 37000 xu, and no record goes to the DLQ
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestASmallGoodwillRefundDoesNotStopARuling`

#### Scenario: Goodwill: A cash goodwill refund cannot empty a ruling
- **GIVEN** a completed cash order of 1000000 whose return of 400000 was rejected and disputed
- **WHEN** the seller refunds the whole order, then 600000, and staff rule for the buyer
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 600000, the ruling gives 400000 in cash owed by ruling, and the seller cannot report it as paid
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestAGoodwillRefundCannotEmptyARulingOnACashOrder`

#### Scenario: Dispute refund: A ruling with nothing left is dead-lettered for CS
- **WHEN** a BUYER_FAVOUR event names a REJECTED return of an order whose other returns hold all of its value
- **THEN** the handler returns an error wrapping `ErrPermanent`, the return stays REJECTED, no undo and no event is written, and `Run` produces the record to the DLQ topic once
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundNoRemainderDeadLettered`

#### Scenario: Dispute refund: A rejection cannot be undone by a decision
- **WHEN** a seller or a `return.decide` caller calls `DecideReturn` to approve a REJECTED return
- **THEN** the call returns `FailedPrecondition` and the return stays REJECTED
- **VERIFIED BY**: `order` `internal/rpc` `TestDecideReturnRejectedStaysTerminal`

#### Scenario: Dispute refund: Two rulings cannot pass the total
- **WHEN** two `RuleReturn` calls for two REJECTED returns of 400000 VND run concurrently on an order of 1000000 VND with an open return of 300000 VND
- **THEN** both succeed, and their undos have the values 400000 and 300000
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnConcurrentSerialised` (Postgres)

## REMOVED Requirements

### Requirement: A ruling on a rejected return re-checks the returnable remainder

**Reason**: A seller can now make a refund at any time, so a ruling that is refused when 1 dong is missing would leave the buyer with nothing.

**Migration**: "A ruling on a rejected return gives what is left" of this capability.
