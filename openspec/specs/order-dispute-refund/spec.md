# order-dispute-refund Specification

## Purpose
Audited refund of a return when a dispute is ruled in the buyer's favour.

## Requirements

### Requirement: The dispute refund is audited before any change

For every `DisputeResolved` event that would change a return, the consumer SHALL write one `audit` event before the first change, with `action=return.dispute_refund`, `target_type=return_request`, `target_id` equal to the return id, `actor_id` equal to the event's `resolver_id`, and `metadata` keys `order_id`, `dispute_id`, `ruling` and `from_status` (the return status name read before the change). If the audit write errors or times out, the consumer SHALL return a transient error and SHALL NOT change the return or emit any event. The consume loop SHALL retry a transient error for the same record until it succeeds, with a per-attempt delay capped at `MaxBackoff` (default 5 s), SHALL NOT commit the record's offset meanwhile and SHALL NOT route it to the DLQ; only an error wrapping `ErrPermanent` goes to the DLQ.

#### Scenario: Dispute refund: Audit event names the resolving admin
- **WHEN** a BUYER_FAVOUR event with `resolver_id`="admin-1", `dispute_id`="d-1" names a REJECTED return "r-1" of order "o-1"
- **THEN** exactly one audit call is made before the first return change, with action `return.dispute_refund`, target `return_request`/"r-1", actor "admin-1" and metadata `order_id`="o-1", `dispute_id`="d-1", `ruling`="DISPUTE_RULING_BUYER_FAVOUR", `from_status`="RETURN_STATUS_REJECTED"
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
- **WHEN** a BUYER_FAVOUR event arrives with an empty `resolver_id`
- **THEN** the handler returns an error wrapping `ErrPermanent`, zero audit calls are made and the return is unchanged
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundMissingResolverPermanent`

### Requirement: Rulings that do not favour the buyer move nothing

The consumer SHALL acknowledge without an audit call, a return change or an outbox row any `DisputeResolved` event whose `status` is REJECTED, whose `ruling` is not BUYER_FAVOUR, whose `return_id` is empty, or whose type is not `platform.engagement.v1.DisputeResolved`.

#### Scenario: Dispute refund: Seller-favour ruling moves no return and no money
- **WHEN** a `DisputeResolved` event (RESOLVED, SELLER_FAVOUR) names a REJECTED return
- **THEN** the event is acknowledged, the return stays REJECTED, zero audit calls and zero outbox rows are written
- **VERIFIED BY**: `order` `internal/events` `TestDisputeSellerFavourNoop`

#### Scenario: Dispute refund: Rejected dispute moves no return and no money
- **WHEN** a `DisputeResolved` event with `status=REJECTED` and a BUYER_FAVOUR ruling field names a return
- **THEN** the event is acknowledged and the return, the audit calls and the outbox are unchanged
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRejectedStatusNoop`

#### Scenario: Dispute refund: Dispute without a return is ignored
- **WHEN** a RESOLVED, BUYER_FAVOUR event arrives with an empty `return_id`
- **THEN** the event is acknowledged and nothing is audited or changed
- **VERIFIED BY**: `order` `internal/events` `TestDisputeNoReturnIdNoop`

#### Scenario: Dispute refund: Other event types are ignored
- **WHEN** an envelope of type `platform.engagement.v1.ReviewCreated` reaches the consumer
- **THEN** it returns nil and writes no dedupe row
- **VERIFIED BY**: `order` `internal/events` `TestDisputeConsumerIgnoresOtherTypes`

#### Scenario: Dispute refund: Seller-favour ruling leaves the return untouched end to end
- **WHEN** an admin resolves a dispute linked to a REJECTED return with ruling SELLER_FAVOUR through the gateway
- **THEN** after 10 s the return is still REJECTED and the audit log holds no `return.dispute_refund` event for it
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestDisputeSellerFavourNoop`

### Requirement: The dispute refund is idempotent and race-safe

The consumer SHALL record each processed `event_id` in `processed_events` under consumer name `order.dispute` only after its effect is applied, SHALL treat a redelivered event id as a no-op, and SHALL apply every return transition as a compare-and-set so that one return is refunded at most once however many events, retries or seller actions reach it.

#### Scenario: Dispute refund: Redelivered event refunds once
- **WHEN** the same BUYER_FAVOUR envelope (same event id) is delivered twice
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
- **WHEN** a record that is not a valid `EventEnvelope`, or whose payload is not a `DisputeResolved`, reaches `HandleRaw`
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
- **THEN** each return ends REFUND_DECIDED with its undo in SELLER_OWES_RULED, never in SELLER_OWES, and one `UndoDecided` with the channel SELLER_CASH exists for it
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
