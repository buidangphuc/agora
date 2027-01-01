# order-dispute-refund Specification

## Purpose
Audited refund of a return when a dispute is ruled in the buyer's favour.

## Requirements

### Requirement: The dispute refund is audited before any change

For every ruling for the buyer (`DisputeChanged` with RESOLVED and BUYER_FAVOUR) that would change a return or its cash, the consumer SHALL write one `audit` event before the first change, with `action=return.dispute_refund`, `target_type=return_request`, `target_id` equal to the return id, `actor_id` equal to the event's `resolver_id`, and `metadata` keys `order_id`, `dispute_id`, `ruling`, `from_status` (the return status name read before the change) and `awarded_value`. Every other outcome SHALL need no audit here, because `engagement` audited it as `dispute.resolve`. If the audit write errors or times out, the consumer SHALL return a transient error and SHALL NOT change the return or emit any event. The consume loop SHALL retry a transient error for the same record until it succeeds, with a per-attempt delay capped at `MaxBackoff` (default 5 s), SHALL NOT commit the record's offset meanwhile and SHALL NOT route it to the DLQ; only an error wrapping `ErrPermanent` goes to the DLQ.

#### Scenario: Dispute refund: Audit event names the resolving admin
- **WHEN** a BUYER_FAVOUR event with `resolver_id`="admin-1", `dispute_id`="d-1" and an award of 300000 names a REJECTED return "r-1" of order "o-1"
- **THEN** exactly one audit call is made before the first return change, with action `return.dispute_refund`, target `return_request`/"r-1", actor "admin-1" and metadata `order_id`="o-1", `dispute_id`="d-1", `ruling`="DISPUTE_RULING_BUYER_FAVOUR", `from_status`="RETURN_STATUS_REJECTED", `awarded_value`="300000"
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundWritesAuditBeforeChange`

#### Scenario: Dispute refund: Audit unavailable leaves the return unchanged
- **WHEN** a BUYER_FAVOUR event arrives while the audit writer returns an error
- **THEN** the handler returns a non-permanent error, the return keeps its status, no `UndoDecided` outbox row is written and the event id is not marked processed
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundAuditDownNoChangeRetried`

#### Scenario: Dispute refund: Missing audit client refuses the change
- **WHEN** the dispute handler is built without an audit gate
- **THEN** the constructor returns an error that names the gate and no handler, so no dispute event can change a return without an audit
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestNewDisputeHandlerRefusesNilGate`

#### Scenario: Dispute refund: Recovery after audit comes back
- **WHEN** `audit` is stopped, an admin resolves a BUYER_FAVOUR dispute on a REJECTED return of a Paid-online order, 20 s later the return is read as still REJECTED, then `audit` is started
- **THEN** within 30 s of `audit` starting the return is REFUND_DECIDED, exactly one `return.dispute_refund` event exists for it with the admin's id as actor, and the `engagement.events.order.dlq` topic holds no record for the dispute
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_loop_test.go` `TestDisputeRunRetriesTransientWithoutDLQ` (tag `@destructive`)

#### Scenario: Dispute refund: Audit outage longer than the retry window is not dead-lettered
- **WHEN** `Run` handles a BUYER_FAVOUR record and the audit writer returns an error on the first 20 attempts, then succeeds
- **THEN** zero records are produced to the DLQ, the offset is not committed before the successful attempt and is committed exactly once after it, every retry delay is at most `MaxBackoff` (5 s by default), and the return ends REFUND_DECIDED
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRunRetriesTransientWithoutDLQ`

#### Scenario: Dispute refund: Event without resolver is a permanent error
- **WHEN** a BUYER_FAVOUR event arrives with an empty `resolver_id`, and another with an award of 0
- **THEN** the handler returns an error wrapping `ErrPermanent` for each, zero audit calls are made, and the return and its hold are unchanged
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundMissingResolverPermanent`

### Requirement: The dispute refund is idempotent and race-safe

The consumer SHALL record each processed `event_id` in `processed_events` under consumer name `order.dispute` only after its effect is applied, SHALL treat a redelivered event id as a no-op, and SHALL keep the version of the last applied event with the hold of the dispute, in the transaction of the change, so that an event with that or an older version changes nothing. Every change SHALL be decided from the state read under the locks of the order row, the return and the undo, so that one return is refunded at most once however many events, retries or seller actions reach it.

#### Scenario: Dispute refund: Redelivered event refunds once
- **WHEN** the same BUYER_FAVOUR envelope (same event id) is delivered twice, and once more after its row in `processed_events` was lost
- **THEN** the return is REFUND_DECIDED, exactly one `UndoDecided` outbox row and exactly one audit call exist
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRedeliveryRefundsOnce`

#### Scenario: Dispute refund: Second ruling event on a refunded return is acknowledged
- **WHEN** two BUYER_FAVOUR events with different event ids name the same return
- **THEN** the return has exactly one `UndoDecided` outbox row and the second event is acknowledged with no audit call
- **VERIFIED BY**: `order` `internal/events` `TestDisputeSecondEventSameReturnRefundsOnce`

#### Scenario: Dispute refund: Auto-approve winning the race does not fail the event
- **WHEN** a BUYER_FAVOUR event names a PENDING return that the sweep approves at the same time
- **THEN** the ruling reads the status under the lock, and the return ends REFUND_DECIDED with one `UndoDecided` row
- **VERIFIED BY**: `order` `internal/events` `TestDisputePendingCASLostContinues`

#### Scenario: Dispute refund: Seller refund winning the race is acknowledged
- **WHEN** a seller decides an APPROVED return between the consumer's read and its transaction
- **THEN** the consumer acknowledges the event, and exactly one `UndoDecided` outbox row exists for the return
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundCASLostAcknowledged`

#### Scenario: Dispute refund: Unknown return is a permanent error
- **WHEN** a BUYER_FAVOUR event names a return id that does not exist
- **THEN** the handler returns an error wrapping `ErrPermanent`, zero audit calls are made and the record goes to the DLQ
- **VERIFIED BY**: `order` `internal/events` `TestDisputeUnknownReturnPermanent`

#### Scenario: Dispute refund: Malformed envelope is dead-lettered
- **WHEN** a record that is not a valid `EventEnvelope`, or whose payload is not a `DisputeChanged`, reaches the handler
- **THEN** the handler returns an error wrapping `ErrPermanent` and nothing is audited or changed
- **VERIFIED BY**: `order` `internal/events` `TestDisputeMalformedRecordPermanent`

### Requirement: The consumer is configured and wired like the payment consumer

`order` SHALL read `ENGAGEMENT_EVENTS_TOPIC` (default `engagement.events`), `ORDER_DISPUTE_CONSUMER_GROUP` (default `order.dispute`) and `ENGAGEMENT_EVENTS_DLQ_TOPIC` (default `engagement.events.order.dlq`), and SHALL always start the dispute consumer, with offsets committed only after a record is applied or dead-lettered.

#### Scenario: Dispute refund: Config exposes the consumer settings
- **WHEN** `order` loads settings with none of the three variables set, then with all three set
- **THEN** the defaults are `engagement.events`, `order.dispute` and `engagement.events.order.dlq`, and the set values replace them
- **VERIFIED BY**: `order` `internal/config` `TestKafkaEngagementConsumerSettings`

#### Scenario: Dispute refund: Consumer does not start without an audit client
- **WHEN** `order` starts with `UPSTREAM_AUDIT_ADDR` unset, in any `ENV`
- **THEN** `config.Load()` returns an error that names `UPSTREAM_AUDIT_ADDR`, so neither the service nor the dispute consumer starts
- **VERIFIED BY**: `contexts/ordering/order/internal/config/config_test.go` `TestUpstreamAddressesRequiredInEveryEnv`

#### Scenario: Dispute refund: Offset is not committed when the DLQ write fails
- **WHEN** a record fails permanently and the DLQ producer returns an error
- **THEN** `Run` does not commit the record's offset
- **VERIFIED BY**: `order` `internal/events` `TestDisputeNoCommitWhenDLQFails`

#### Scenario: Dispute refund: Return linked to another order is refused
- **WHEN** a BUYER_FAVOUR event carries an `order_id` that differs from the stored return's order id
- **THEN** the handler returns an error wrapping `ErrPermanent`, zero audit calls are made and the return is unchanged
- **VERIFIED BY**: `order` `internal/events` `TestDisputeOrderMismatchPermanent`

### Requirement: A ruling for the buyer decides the refund of the return

The `order` dispute consumer SHALL, on a `DisputeChanged` event with `status=RESOLVED` and `ruling=BUYER_FAVOUR`, apply the ruling in one transaction, with or without a hold, and close the hold of the return in it. For a PENDING, APPROVED or REJECTED return it SHALL decide the refund: status `REFUND_DECIDED`, the undo with actor DISPUTE, and the events of `undo-record`. For an order without `paid_at` (cash on delivery) the cash SHALL start in SELLER_OWES_RULED. For a return whose cash is in SELLER_OWES or SELLER_SAYS_PAID it SHALL move the cash to SELLER_OWES_RULED, whatever its age; the amounts of the undo SHALL stay as they are. Every other decided return SHALL stay as it is, without an audit call. A return of a CANCELLED order SHALL NOT be refunded, because the cancel gave everything back; the consumer SHALL acknowledge the event with one WARN line and without an audit call.
With `whole_award` the refund SHALL be all that the claim can get at that moment, like a decision without an award, also when that is more than `awarded_value`. Without it the refund SHALL be a part: the `awarded_value`, goods first, up to what the claim can get at that moment. A part SHALL close the goods by the rule for every undo, so exactly when the undone goods reach what was paid for them (`undo-record`), and SHALL make no shipping due. The consumer SHALL follow the flag and SHALL NOT compare amounts. The undo SHALL keep its asked value and the award, and of a whole award that gives more its own value. An undo that cannot be calculated SHALL be a permanent error that changes nothing: the hold stays open and the record goes to the DLQ once, so that the events behind it are handled.

#### Scenario: Dispute refund: Rejected return of an online-paid order is refunded
- **WHEN** a `DisputeChanged` event (RESOLVED, BUYER_FAVOUR) names a REJECTED return of a Paid-online order whose remaining returnable amount covers the return
- **THEN** the return ends REFUND_DECIDED and exactly one `UndoDecided` outbox row exists for it with what the claim asked for as its asked value and the award of the event as its value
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
- **THEN** each return ends REFUND_DECIDED with its undo in SELLER_OWES_RULED, never in SELLER_OWES, and one `UndoDecided` with the channel SELLER_CASH exists for it
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeBuyerFavourCashIsOwedByRuling`

#### Scenario: Dispute refund: Return already refunded is left unchanged
- **WHEN** a BUYER_FAVOUR event names a return that is already REFUND_DECIDED and paid online
- **THEN** the event is acknowledged, the return stays REFUND_DECIDED, the outbox still holds exactly one `UndoDecided` row and zero audit calls are made
- **VERIFIED BY**: `order` `internal/events` `TestDisputeBuyerFavourAlreadyRefundedNoop`

#### Scenario: Dispute refund: Ruling reaches the refund end to end
- **WHEN** an admin resolves a dispute linked to a REJECTED return of a Paid-online order with ruling BUYER_FAVOUR through the gateway
- **THEN** within 15 s the buyer's `GetReturnRequest` shows REFUND_DECIDED and the order's payment shows one refund of the return amount
- **VERIFIED BY**: e2e `features/order/dispute_refund.feature` "Dispute refund: Ruling reaches the refund end to end"

#### Scenario: Return endings: A ruling on a return settled outside changes nothing
- **WHEN** a BUYER_FAVOUR event names a cash return that is REFUND_DECIDED, with its cash in SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED
- **THEN** the event is acknowledged and recorded as processed, the cash keeps its state, an open hold is closed, and zero transitions, audit calls and outbox rows are made
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeBuyerFavourDecidedCashNoop`

#### Scenario: Dispute refund: A ruling for the seller changes nothing
- **WHEN** a `DisputeChanged` event with SELLER_FAVOUR, and one with the status REJECTED, name a PENDING return, an APPROVED one and a refund that was paid online
- **THEN** each is acknowledged, no permission of a user is involved, and no return, undo or audit entry is written
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingForTheSellerChangesNothing`

#### Scenario: Dispute ruling: A ruling after day 7 still changes the cash

- **GIVEN** a completed cash order whose seller reported the cash of a return as paid
- **WHEN** the buyer disputes on day 6, the sweep runs on day 8, and staff rule for the buyer on day 9
- **THEN** the cash is SELLER_SAYS_PAID until the ruling and SELLER_OWES_RULED after it, its amounts have not changed, one `UndoProgressed` has the actor DISPUTE and the stage before IN_DISPUTE, and the seller cannot report it again
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestARulingAfterDaySevenStillChangesTheCash`

#### Scenario: Dispute ruling: A part is awarded

- **GIVEN** a rejected return of all goods out of a change of mind, 397000, of an order of 392000 dong and 37000 xu, paid online and disputed
- **WHEN** staff award 100000, which the event names as a part
- **THEN** the undo has the value 100000 with 91376 dong, 8624 xu and a voucher part of 12594, it asked for 397000 and was awarded 100000, 329000 of the order are not undone, and `all_goods_undone` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestAPartIsAwarded`

#### Scenario: Dispute ruling: A part above the goods gives some of the shipping

- **GIVEN** a rejected return of all goods as defective, 429000 with the shipping of 32000, of an order of 392000 dong and 37000 xu, paid online and disputed
- **WHEN** staff award 400000, which the event names as a part
- **THEN** the undo has 397000 of goods and 3000 of shipping, with 365502 dong, 34498 xu and a voucher part of 50000, it was awarded 400000, `all_goods_undone` and `closes_goods` are true, and 29000 of the shipping are not undone
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestAPartIsAwarded`

#### Scenario: Dispute ruling: An award that equals the goods closes them and gives no fee

- **GIVEN** two equal orders with 397000 for goods and 32000 for shipping, each with a rejected and disputed return of all goods as defective, 429000
- **WHEN** staff award the part of 397000 on the first and everything on the second, and the seller then gives the shipping of the first back as goodwill
- **THEN** both rulings have `all_goods_undone` and `closes_goods` and the sold count falls once for each order; the first gives no shipping and the second 32000, and the goodwill refund is accepted without `closes_goods`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestAnAwardThatEqualsTheGoodsClosesThem`

#### Scenario: Dispute ruling: Everything means everything at the ruling

- **GIVEN** two equal orders of 500000, each with a rejected return of 300000 that was disputed while another return of 400000 was open, so that the limit is 100000
- **WHEN** the open return is rejected on both, and staff then award 100000, once as `whole_award` and once without the flag
- **THEN** the first ruling gives 300000 with `awarded_value` 300000, and the second 100000 with `awarded_value` 100000 and `all_goods_undone` false
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestAWholeAwardGivesWhatTheClaimCanGetNow`

#### Scenario: Dispute ruling: Every state has its row

- **WHEN** rulings for the buyer, for the seller and a rejected dispute reach a return in every status and every state of its cash, online and cash, with an open hold, with an unconfirmed one and without one
- **THEN** claim, cash, hold and events are those of the table of the design
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestEveryRulingHasItsRow`

#### Scenario: Dispute ruling: One broken order does not stop the others

- **WHEN** a ruling names a return whose undo cannot be calculated, and a ruling about another order follows
- **THEN** the first goes to the DLQ after one attempt and its hold stays open, and the second is applied
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_loop_test.go` `TestARulingThatCannotBeCalculatedIsParked`

#### Scenario: Dispute refund: A ruling on a cancelled order changes nothing

- **WHEN** BUYER_FAVOUR events name a PENDING, an APPROVED and a REJECTED return of cancelled orders, followed by one of a completed order
- **THEN** the first three are acknowledged and recorded as processed without an audit call, an undo, an open hold or a dead letter, and the fourth is refunded
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestARulingOnACancelledOrderChangesNothing`

### Requirement: A ruling on a rejected return gives what is left

A ruling for the buyer on a REJECTED return SHALL be decided in a transaction that locks the order row. It SHALL give everything or the part that staff awarded, goods first, and never more than the limit of the return at that moment: what its claim can get with the actor DISPUTE beside the open claims and beside the holds that were opened before its own (`dispute-holds`). Everything of a claim without goods is the stored amount, cut to the goods that are neither undone nor reserved, and no shipping. Everything of a return of goods is the units that no other open claim, no undo and no earlier hold has, at their value and at most those same goods, and the shipping that is left when every unit of the order counts as undone after it (`undo-record`), whatever the reason was. A claim without goods on the same order SHALL NOT stop a ruling. The units and the amounts of other open claims SHALL NOT change. The undo SHALL keep as its asked value what the claim is worth before these caps. The ruling SHALL be refused only when the limit is 0: when nothing is left to give, and while goods that were paid are not undone but open claims or earlier holds leave none of them, so that a ruling never uses up the units for the shipping fee alone. The return SHALL then stay REJECTED, and the consumer SHALL fail the event with `ErrPermanent`, log return id, dispute id and reason, and route the record to the DLQ once. When nothing is left to give, the hold SHALL be closed as ruled for the buyer without an event, also when the dispute was shown. When open claims or earlier holds have what is left, the ruling SHALL wait: nothing SHALL be written, an open hold SHALL stay open, and the same record sent again after they ended SHALL apply the ruling to what is left then.

#### Scenario: Dispute refund: Rejected return that still fits is refunded
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 600000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of 400000
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnFitsBoundary`

#### Scenario: Dispute refund: Rejected return that no longer fits gets the rest
- **WHEN** `RuleReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 700000 VND
- **THEN** the return becomes REFUND_DECIDED with one undo of the value 300000 and the asked value 400000, and the other returns can still be decided in full
- **VERIFIED BY**: `order` `internal/store` `TestRuleReturnIsCutToTheRemainder`

#### Scenario: Goodwill: A small refund does not stop a ruling
- **GIVEN** an online order and a completed cash order, each of 392000 dong and 37000 xu, whose returns of all units as defective, 429000 with the shipping, were rejected and are not disputed yet
- **WHEN** the seller asks to give 1 of the goods of each back, and the returns are then disputed and ruled for the buyer
- **THEN** the online refund is accepted and its ruling gives 428999 with 391999 dong, the cash refund fails with `REFUND_ABOVE_REST` and its ruling gives 429000 with 392000 dong owed by ruling, both give 37000 xu, and no record goes to the DLQ
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestASmallGoodwillRefundDoesNotStopARuling`

#### Scenario: Goodwill: A cash goodwill refund cannot empty a ruling
- **GIVEN** a completed cash order of 1000000 whose return of 400000 was rejected and disputed
- **WHEN** the seller refunds the whole order, then 600000, and staff rule for the buyer
- **THEN** the first fails with `REFUND_ABOVE_REST` and `goods_left` 600000, the ruling gives 400000 in cash owed by ruling, and the seller cannot report it as paid
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestAGoodwillRefundCannotEmptyARulingOnACashOrder`

#### Scenario: Dispute refund: A ruling with nothing left is dead-lettered for CS
- **WHEN** a BUYER_FAVOUR event names a REJECTED return of an order whose other returns are decided and took all of its value
- **THEN** the handler returns an error wrapping `ErrPermanent`, the return stays REJECTED, its hold is closed, no undo and no event is written, and `Run` produces the record to the DLQ topic once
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

#### Scenario: Dispute refund: A confirmed dispute with nothing left tells no defeat

- **GIVEN** a rejected return whose unconfirmed hold staff closed, an order that was then given back in full as goodwill, and the late announcement that opened the hold again
- **WHEN** staff rule for the buyer
- **THEN** the stage goes from IN_DISPUTE to RETURN_REJECTED, the hold reads `ruled_for_buyer`, the outbox holds no `ReturnChanged` with the id `...:closed`, and the record is in the DLQ once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestARulingWithNothingLeftTellsNoDefeat`

### Requirement: A dispute that the buyer loses ends what it held

On a `DisputeChanged` event with SELLER_FAVOUR, and on one with the status REJECTED, the consumer SHALL close the hold of the return in one transaction, without an audit call. A REJECTED return SHALL keep its status and its value SHALL be free again. Cash in SELLER_SAYS_PAID SHALL become CASH_DONE. Cash in SELLER_OWES SHALL become CASH_CLOSED after a ruling for the seller, and SHALL stay owed after a rejected dispute. Cash that the seller reported after the last try of the buyer SHALL stay in SELLER_SAYS_PAID after a rejected dispute, with 7 days from then to answer it (`dispute-holds`), because staff looked at owed cash and not at the report. Every other return SHALL stay as it is, except that a rejected return that the ended hold blocked, because it held all the goods, SHALL get 7 more days to dispute (`dispute-holds`). When the stage changes, one event with the actor DISPUTE SHALL say so; a hold that was never confirmed SHALL end without an event for a rejected return. An event without a `return_id` SHALL be a permanent error; one of another type SHALL be acknowledged without a trace.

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

### Requirement: The units of a disputed return and of a part stay taken

A GOODS return with an open hold SHALL keep its units from new returns and from the limit of a hold that is opened later, but not from the decision of a return that is already open. They SHALL be free again when the buyer lost the dispute. When a ruling awards a part, every line of its undo SHALL have `counts_as_undone` false: nobody can claim these units again, and they SHALL make no shipping due, neither with the part nor with a later return. When the goods are closed SHALL follow the one rule of `undo-record`, for a part as for every undo. A whole award SHALL count its units as every refund does. The limit of a return of goods SHALL hold the shipping when every unit of the order counts as undone after it, also when the buyer did not ask for it. The limit of a claim without goods SHALL hold goods only. While such a claim is REJECTED with an open hold, a return of goods on its order SHALL fail with `CLAIMED_WITHOUT_GOODS`, as while the claim is open or decided; after a lost dispute it SHALL block nothing. A claim without goods that came after a rejected return SHALL stop neither the dispute about that return nor its ruling. The limit SHALL be 0 while open claims and earlier holds leave no goods although goods that were paid are not undone, so that no ruling gives the shipping alone and uses up the units.

#### Scenario: Dispute units: Held units are not free

- **GIVEN** an order with two units of one line, whose return of one unit was rejected
- **WHEN** the buyer disputes it and then claims two units, and then one
- **THEN** the first claim fails with `RETURN_UNITS_TAKEN` and the second is accepted, and after the dispute is lost the disputed unit can be claimed
- **AND** on an equal order, where a return of both units is open already, the hold is refused with `DISPUTE_NOT_ALLOWED` and that return is decided in full
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestHeldUnitsAreNotFree`

#### Scenario: Dispute units: The units of a part are taken and not undone

- **GIVEN** a completed order of two units paid online, whose return of the first unit was rejected and disputed
- **WHEN** staff award a part of it, the buyer claims the first unit again, and then returns the second as defective
- **THEN** the line of the ruling has `counts_as_undone` false, the claim of the first unit fails with `RETURN_UNITS_TAKEN`, and the refund of the second has `all_goods_undone` and `closes_goods` false and no shipping, and the sold count stays; a goodwill refund of the rest of the goods then has both true by amount, gives no shipping, and the sold count falls once
- **AND** with a whole award on an equal order the second refund closes the goods and gives the shipping
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestTheUnitsOfAPartAreTakenAndNotUndone`

#### Scenario: Dispute units: The limit holds the shipping of a ruling

- **GIVEN** two equal orders with 397000 for goods and 32000 for shipping, whose return of all goods out of a change of mind asked for 397000 and was rejected
- **WHEN** the first is disputed, the seller then tries to give the shipping back as goodwill, and staff award everything; on the second the seller gives the shipping back before the dispute
- **THEN** the first limit is 429000, the goodwill refund fails with `REFUND_ABOVE_REST` and `shipping_left` 0, and the ruling gives 429000; the second limit is 397000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestTheLimitHoldsTheShippingOfARuling`

#### Scenario: Dispute units: A disputed claim without goods gives goods only

- **GIVEN** an order with 397000 for goods and 32000 for shipping, whose claim of 397000 without goods was rejected
- **WHEN** the buyer disputes it, the seller gives the shipping back as goodwill, and staff award everything
- **THEN** the limit is 397000, the goodwill refund is accepted, and the ruling gives 397000 goods and no shipping and has `closes_goods`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestADisputedClaimWithoutGoodsGivesGoodsOnly`

#### Scenario: Dispute units: A disputed claim without goods blocks a return

- **GIVEN** an order with 397000 for goods, whose claim of 100000 without goods was rejected
- **WHEN** the buyer asks for a return of one unit with an unconfirmed hold on that claim, with a confirmed one, after staff awarded 100000, and on an equal order after he lost the dispute
- **THEN** the first three fail with `CLAIMED_WITHOUT_GOODS` and the last is accepted, and with the hold open a second claim of 297000 without goods is accepted and one of 297001 is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestADisputedClaimWithoutGoodsBlocksAReturn`

#### Scenario: Dispute units: A dispute that could give only the fee is refused

- **GIVEN** two equal orders with 397000 for goods and 32000 for shipping, whose return of all units as defective was rejected, and then a pending claim of 397000 without goods
- **WHEN** the buyer disputes the return, and again, within 7 days after its rejection, when the claim was rejected on the first order and decided on the second
- **THEN** the hold is refused with `DISPUTE_NOT_ALLOWED` and DISPUTE is not offered while the claim is pending, and after it the limits are 429000 and 32000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestADisputeThatCouldGiveOnlyTheFeeIsRefused`

#### Scenario: Dispute units: A ruling with a hold waits for open claims

- **GIVEN** the same order with the claim pending, and a hold on the rejected return that staff had closed and a late announcement opened again
- **WHEN** staff rule for the buyer with everything, the claim is then rejected, on an equal order decided, and the record is sent again from the DLQ
- **THEN** after the first try the hold stores 0, is open with the version of its announcement and is counted by the gauge, the return stays REJECTED, no undo and no event is written, and the record is in the DLQ once
- **AND** the record that is sent again gives 429000, and on the equal order the shipping of 32000 alone, and closes the hold as `ruled_for_buyer`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestARulingWithAHoldWaitsForOpenClaims`
