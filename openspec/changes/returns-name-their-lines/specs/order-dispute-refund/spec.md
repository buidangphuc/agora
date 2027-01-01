## MODIFIED Requirements

### Requirement: A ruling on a rejected return gives what is left

A ruling for the buyer on a REJECTED return SHALL be decided in a transaction that locks the order row. Of a claim without goods it SHALL give the stored amount, cut to the goods that are neither undone nor reserved by an open claim (`return-refund-settlement`), and no shipping, and the undo SHALL keep the stored amount as its asked value. Of a return of goods it SHALL give the units that no other open claim and no undo has, at their value and at most those same goods, and the shipping that is left when every unit of the order counts as undone after it (`undo-record`), whatever the reason was. A claim without goods on the same order SHALL NOT stop it. The units and the amounts of other open claims SHALL NOT change. It SHALL be refused when nothing is left to give, and while goods that were paid are not undone but open claims leave none of them, so that a ruling never uses up the units for the shipping fee alone. The return SHALL then stay REJECTED and the consumer SHALL fail the event with `ErrPermanent`, log return id, dispute id and reason, and route the record to the DLQ.

#### Scenario: Dispute refund: Rejected return that still fits is refunded
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 600000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of 400000
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnFitsBoundary`

#### Scenario: Dispute refund: Rejected return that no longer fits gets the rest
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 700000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of the value 300000 and the asked value 400000, and the other returns can still be decided in full
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnIsCutToTheRemainder`

#### Scenario: Goodwill: A small refund does not stop a ruling
- **GIVEN** an online order and a completed cash order, each of 392000 dong and 37000 xu, whose returns of all units as defective, 429000 with the shipping, were rejected and disputed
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

#### Scenario: Return lines: A ruling does not return a unit twice

- **WHEN** a return of two units is rejected, one of them is claimed again and decided, and staff then rule for the buyer on the first; on an equal order both units were claimed again
- **THEN** the ruling returns the one unit that is free, and on the second order it is refused, its record goes to the DLQ once and the return stays REJECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingDoesNotReturnAUnitTwice`

#### Scenario: Return lines: A ruling waits for a claim that holds all goods

- **WHEN** a return of all units of the worked order as defective is rejected, the buyer claims 397000 without goods, and staff rule for him on the return while that claim is pending; the claim is then rejected, on an equal order decided, and the event is sent again
- **THEN** the first ruling is refused, its record goes to the DLQ once, the return stays REJECTED and no undo is written; after the rejection the ruling gives 429000, and on the equal order the shipping of 32000 alone
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingWaitsForAClaimThatHoldsAllGoods`

#### Scenario: Return lines: A ruling gives the shipping whatever the reason

- **WHEN** a return of all goods out of a change of mind is rejected and staff rule for the buyer, and in another case the ruling is for one of three units
- **THEN** the first gives all goods and the shipping of 32000, the second 82396 and no shipping
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingGivesTheShippingWhateverTheReason`

#### Scenario: Return lines: A rejected claim without goods gets what a return left

- **WHEN** a claim of 397000 without goods on the worked order is rejected, one of its three units is then returned and decided, and staff rule for the buyer on the claim; and on an equal order nothing was returned
- **THEN** the return is accepted and gives 82396, the ruling 314604 with the asked value 397000 and no shipping, and on the equal order the ruling gives 397000 and no shipping
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARejectedClaimWithoutGoodsGetsWhatAReturnLeft`
