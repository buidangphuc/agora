## MODIFIED Requirements

### Requirement: A dispute that the buyer loses ends what it held

On a `DisputeChanged` event with SELLER_FAVOUR, and on one with the status REJECTED, the consumer SHALL close the hold of the return in one transaction, without an audit call. A REJECTED return SHALL keep its status and its value SHALL be free again. Cash in SELLER_SAYS_PAID SHALL become CASH_DONE. Cash in SELLER_OWES SHALL become CASH_CLOSED after a ruling for the seller, and SHALL stay owed after a rejected dispute. Cash that the seller reported after the last try of the buyer SHALL stay in SELLER_SAYS_PAID after a rejected dispute, with 7 days from then to answer it (`dispute-holds`), because staff looked at owed cash and not at the report. Every other return SHALL stay as it is. When the stage changes, one event with the actor DISPUTE SHALL say so; a hold that was never confirmed SHALL end without an event for a rejected return. An event without a `return_id` SHALL be a permanent error; one of another type SHALL be acknowledged without a trace.

#### Scenario: Dispute ruling: A ruling for the seller ends the hold

- **WHEN** staff rule for the seller on a disputed rejection, a reported cash and an owed cash
- **THEN** the return stays REJECTED, the cash becomes CASH_DONE and CASH_CLOSED, the holds are closed, and one event for each names the stage before IN_DISPUTE and the actor DISPUTE
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestARulingForTheSellerEndsTheHold`

#### Scenario: Dispute refund: Seller-favour ruling moves no return and no money

- **WHEN** a `DisputeChanged` event (RESOLVED, SELLER_FAVOUR) names a REJECTED return
- **THEN** the event is acknowledged, the return stays REJECTED, and zero audit calls and zero undos are written
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeSellerFavourNoop`

#### Scenario: Dispute refund: Rejected dispute moves no return and no money

- **WHEN** a `DisputeChanged` event with `status=REJECTED` names a rejected return, a cash that was reported before the dispute and an owed cash
- **THEN** the return stays REJECTED, the reported cash is CASH_DONE, the owed cash stays SELLER_OWES, no undo is written and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeRejectedStatusNoop`

#### Scenario: Dispute refund: Dispute without a return is ignored

- **WHEN** an event arrives with an empty `return_id`
- **THEN** the handler returns an error wrapping `ErrPermanent`, and nothing is audited, held or changed
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeNoReturnIdNoop`

#### Scenario: Dispute refund: Other event types are ignored

- **WHEN** envelopes of the types `platform.engagement.v1.ReviewCreated` and `platform.engagement.v1.ReviewHidden` reach the consumer
- **THEN** it returns nil and writes no dedupe row
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeConsumerIgnoresOtherTypes`

#### Scenario: Dispute refund: Seller-favour ruling leaves the return untouched end to end

- **WHEN** the golden `DisputeChanged` of `engagement` for a ruling for the seller reaches the consumer of a REJECTED return
- **THEN** the return is still REJECTED, its hold is closed, and no `return.dispute_refund` was audited
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_contract_test.go` `TestTheEventsOfEngagementAreRead`

#### Scenario: Dispute ruling: A seller who bears nothing is still compensated

- **GIVEN** reported cash of a goodwill refund borne by AGORA
- **WHEN** staff rule for the seller
- **THEN** the cash is CASH_DONE and `payment` is asked about it as after a confirmation of the buyer
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestALostDisputeStillAsksForTheCompensation`
