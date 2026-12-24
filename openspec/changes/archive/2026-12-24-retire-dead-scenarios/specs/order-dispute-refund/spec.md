## MODIFIED Requirements

### Requirement: The dispute refund is audited before any change

For every `DisputeResolved` event that would change a return, the consumer SHALL write one `audit` event before the first change, with `action=return.dispute_refund`, `target_type=return_request`, `target_id` equal to the return id, `actor_id` equal to the event's `resolver_id`, and `metadata` keys `order_id`, `dispute_id`, `ruling` and `from_status` (the return status name read before the change). If the audit write errors or times out, the consumer SHALL return a transient error and SHALL NOT change the return or emit any event. The consume loop SHALL retry a transient error for the same record until it succeeds, with a per-attempt delay capped at `MaxBackoff` (default 5 s), SHALL NOT commit the record's offset meanwhile and SHALL NOT route it to the DLQ; only an error wrapping `ErrPermanent` goes to the DLQ.

#### Scenario: Dispute refund: Audit event names the resolving admin
- **WHEN** a BUYER_FAVOUR event with `resolver_id`="admin-1", `dispute_id`="d-1" names a REJECTED return "r-1" of order "o-1"
- **THEN** exactly one audit call is made before the first return change, with action `return.dispute_refund`, target `return_request`/"r-1", actor "admin-1" and metadata `order_id`="o-1", `dispute_id`="d-1", `ruling`="DISPUTE_RULING_BUYER_FAVOUR", `from_status`="RETURN_STATUS_REJECTED"
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundWritesAuditBeforeChange`

#### Scenario: Dispute refund: Audit unavailable leaves the return unchanged
- **WHEN** a BUYER_FAVOUR event arrives while the audit writer returns an error
- **THEN** the handler returns a non-permanent error, the return keeps its status, no `ReturnRefunded` outbox row is written and the event id is not marked processed
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundAuditDownNoChangeRetried`

#### Scenario: Dispute refund: Missing audit client refuses the change
- **WHEN** the dispute handler is built without an audit gate
- **THEN** the constructor returns an error that names the gate and no handler, so no dispute event can change a return without an audit
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestNewDisputeHandlerRefusesNilGate`

#### Scenario: Dispute refund: Recovery after audit comes back
- **WHEN** `audit` is stopped, an admin resolves a BUYER_FAVOUR dispute on a REJECTED return of a Paid-online order, 20 s later the return is read as still REJECTED, then `audit` is started
- **THEN** within 30 s of `audit` starting the return is REFUNDED, exactly one `return.dispute_refund` event exists for it with the admin's id as actor, and the `engagement.events.order.dlq` topic holds no record for the dispute
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_loop_test.go` `TestDisputeRunRetriesTransientWithoutDLQ` (tag `@destructive`)

#### Scenario: Dispute refund: Audit outage longer than the retry window is not dead-lettered
- **WHEN** `Run` handles a BUYER_FAVOUR record and the audit writer returns an error on the first 20 attempts, then succeeds
- **THEN** zero records are produced to the DLQ, the offset is not committed before the successful attempt and is committed exactly once after it, every retry delay is at most `MaxBackoff` (5 s by default), and the return ends REFUNDED
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRunRetriesTransientWithoutDLQ`

#### Scenario: Dispute refund: Event without resolver is a permanent error
- **WHEN** a BUYER_FAVOUR event arrives with an empty `resolver_id`
- **THEN** the handler returns an error wrapping `ErrPermanent`, zero audit calls are made and the return is unchanged
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundMissingResolverPermanent`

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
