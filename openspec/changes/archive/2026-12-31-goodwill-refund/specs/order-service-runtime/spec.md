## MODIFIED Requirements

### Requirement: The dispute consumer retries transient errors until applied on the SDK consume loop

The `engagement.events` dispute consumer SHALL run on `consume.Consumer` with `MaxAttempts` set to `math.MaxInt32`, `MaxBackoff` 5 seconds and `MaxPollRecords` 1, and SHALL start in every ENV (the audit connection is always configured). A transient error, including an audit outage, SHALL be retried for the same record with a per-attempt delay of at most 5 seconds, SHALL NOT commit the offset meanwhile and SHALL NOT produce to the DLQ. An error wrapping `ErrPermanent` SHALL be parked on `ENGAGEMENT_EVENTS_DLQ_TOPIC` at once. The `DisputeConsumerStartDecision` function SHALL NOT exist. During an `audit` outage the consumer stalls its partition on the record being applied until audit answers (accepted behaviour; `payment.events` has its own client and group and is unaffected).

#### Scenario: An audit outage is retried without dead-lettering
- **WHEN** `audit` fails the first 12 audit writes for a BUYER_FAVOUR `DisputeResolved` event and then answers
- **THEN** zero records are produced to the DLQ, the offset is committed exactly once after the successful attempt, every retry delay is at most 5 seconds, and the return ends REFUND_DECIDED
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRunRetriesTransientWithoutDLQ`

#### Scenario: A return that no longer fits the order is parked at once
- **WHEN** a BUYER_FAVOUR event names a REJECTED return of an order that has nothing left to give back
- **THEN** the handler runs once, the return stays REJECTED, and the DLQ receives the record
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundNoRemainderDeadLettered`

#### Scenario: The offset is not committed when the DLQ write fails (dispute)
- **WHEN** a dispute record fails permanently and the DLQ producer returns an error
- **THEN** the offset of that record is not committed and the same record is delivered again
- **VERIFIED BY**: `order` `internal/events` `TestDisputeNoCommitWhenDLQFails`

#### Scenario: A redelivered dispute event refunds once
- **WHEN** the same BUYER_FAVOUR event id is delivered twice for an APPROVED return of a paid order
- **THEN** the return reads REFUND_DECIDED, exactly one `ReturnRefunded` outbox row exists and one `processed_events` row exists for consumer `order.dispute`
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRedeliveryRefundsOnce`

#### Scenario: The dispute audit event names the resolving admin
- **WHEN** a BUYER_FAVOUR event with resolver id "admin-9" changes a PENDING return
- **THEN** exactly one audit event exists with action `return.dispute_refund`, actor id "admin-9", target type `return_request` and the return id, written before the return changes
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundWritesAuditBeforeChange`

#### Scenario: No start-decision function remains
- **WHEN** the exported identifiers of `internal/app` and `internal/events` are listed
- **THEN** `DisputeConsumerStartDecision` is not among them
- **VERIFIED BY**: `order` `internal/app` `TestNoDisputeStartDecision`
