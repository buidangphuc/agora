## ADDED Requirements

### Requirement: Outbox rows publish in aggregate order with headers

`outbox.Publisher` SHALL be `PublishRecord(ctx, *kgo.Record) error`. The relayer SHALL publish every row as a record keyed by `AggregateID`, on the row's `Topic` or else the relayer's `Topic`, with the `kafkax` headers `event-id`, `event-type`, `x-request-id` and the `traceparent` stored at enqueue. Order SHALL hold per aggregate: a row SHALL NOT be claimed while an older unpublished row of the same aggregate exists, whether it is backing off, leased or parked; other aggregates SHALL NOT be held back. One relay batch SHALL be bounded by half of `Outbox.ClaimLock` (`OUTBOX_CLAIM_LOCK`). `EnqueueTx` SHALL reject an empty `EventID` with `ErrEmptyEventID`, and `Store.Purge(ctx, olderThan)` SHALL delete only published rows older than the duration. Only record-level errors (`MessageTooLarge`, `RecordListTooLarge`, `CorruptMessage`, `InvalidRecord`, `InvalidTimestamp`, or an error wrapped with `outbox.Permanent`) SHALL park a row; every other error SHALL retry with capped backoff, logging at ERROR once attempts exceed `RelayerOptions.AlertAfter`. `Store.Requeue` and `Store.RequeueParked` SHALL return parked rows to pending with attempts reset. The head scan SHALL resume after the last claimed aggregate and wrap around, so every aggregate is served. `SchemaSQL` SHALL create the table of a service that has none.

#### Scenario: Rows of one aggregate publish in enqueue order
- **WHEN** several rows of one aggregate are enqueued, some in the same transaction
- **THEN** they are published in enqueue order
- **VERIFIED BY**: `packages/go/pkg/outbox` `TestOrderPerAggregate`

#### Scenario: A failing row blocks its own aggregate only
- **WHEN** an older row of aggregate A fails and rows of A and B are pending
- **THEN** B's rows are published and A's newer rows wait
- **VERIFIED BY**: `TestFailingRowBlocksItsAggregateOnly`

#### Scenario: Topic-level errors do not park rows
- **WHEN** publishing fails with `UnknownTopicOrPartition` or a topic authorization error
- **THEN** the row backs off and stays pending, and a `MessageTooLarge` error parks it
- **VERIFIED BY**: `TestPublishErrorClassification`

#### Scenario: High aggregate keys are not starved
- **WHEN** more aggregates have a backlog than the batch size
- **THEN** every aggregate publishes a row within a bounded number of passes
- **VERIFIED BY**: `TestHeadScanCursorServesEveryAggregate`

#### Scenario: A parked row keeps blocking its aggregate
- **WHEN** a row of aggregate A is parked as failed
- **THEN** newer rows of A are not claimed
- **VERIFIED BY**: `packages/go/pkg/outbox/outbox_test.go` `TestNonRetriableErrorParksAndRequeueResumes`

#### Scenario: Published records carry the headers
- **WHEN** a row is enqueued in a context with a request id and a trace
- **THEN** the published record has `event-id`, `event-type`, `x-request-id` and `traceparent` headers
- **VERIFIED BY**: `TestPublishedRecordCarriesHeaders`

#### Scenario: A row topic overrides the relayer topic
- **WHEN** one row names a topic and another does not
- **THEN** the first goes to its topic and the second to the relayer's
- **VERIFIED BY**: `TestRowTopicOverridesRelayerTopic`

#### Scenario: A blocked broker cannot outlive the claim lock
- **WHEN** the publisher blocks
- **THEN** `RelayOnce` returns before the claim lock expires and the rows are released
- **VERIFIED BY**: `TestRelayBatchBoundedUnderBlockingPublisher`

#### Scenario: Empty event ids are rejected
- **WHEN** `EnqueueTx` gets a row with an empty `EventID`
- **THEN** it returns `ErrEmptyEventID` and inserts nothing
- **VERIFIED BY**: `TestEnqueueRejectsEmptyEventID`

#### Scenario: Purge removes old published rows only
- **WHEN** `Purge` runs over published, pending and recent rows
- **THEN** only published rows older than the duration are deleted
- **VERIFIED BY**: `TestPurgeDeletesOnlyOldPublishedRows`

## MODIFIED Requirements

### Requirement: Outbox relays rows with retry and park

`outbox.NewStore(pool, table)` SHALL operate on an existing table with the shared column set. `EnqueueTx(ctx, tx, Row)` SHALL insert inside the caller's transaction. `outbox.Relayer` SHALL be a lifecycle component. On each poll it SHALL:
- claim up to `BatchSize` pending, available, unlocked rows with `FOR UPDATE SKIP LOCKED`, locking them for `ClaimLock`;
- publish each row by key `aggregate_id`;
- on success, mark the row published;
- on a record-level error (see "Outbox rows publish in aggregate order with headers"), set status `failed` (parked);
- on any other failure, increment `attempts`, store the error, set `available_at` to now plus `min(base·2^(attempts-1), max)` and keep the row pending, without an attempt limit.

#### Scenario: A published row is not relayed twice
- **WHEN** a row is enqueued and two relayers poll concurrently
- **THEN** it is published exactly once and marked published
- **VERIFIED BY**: `packages/go/pkg/outbox` `TestConcurrentRelayersPublishOnce`

#### Scenario: A failing row backs off and is parked
- **WHEN** publishing one row keeps failing with a transient error, and publishing another fails with a record-level error
- **THEN** the first row's `available_at` grows between attempts up to the maximum backoff and its status stays `pending`, the second row's status is `failed` after one attempt, and rows of other aggregates still publish
- **VERIFIED BY**: `packages/go/pkg/outbox/outbox_test.go` `TestTransientFailureBacksOffAndNeverParks`; `packages/go/pkg/outbox/outbox_test.go` `TestNonRetriableErrorParksAndRequeueResumes`

#### Scenario: Enqueue rolls back with the business transaction
- **WHEN** `EnqueueTx` runs in a transaction that is rolled back
- **THEN** no outbox row exists
- **VERIFIED BY**: `TestEnqueueRollsBackWithTx`

### Requirement: Batch consumer

`consume.NewBatchConsumer(client, h BatchHandler, dlq DLQProducer, o BatchOptions) (*BatchConsumer, error)` with `BatchHandler func(ctx, []Record) error` SHALL hand each fetched batch to h; on nil it SHALL commit; on an error wrapped with `Permanent` it SHALL send every record of the batch to the DLQ with the same headers as the per-record consumer and then commit; on any other error it SHALL retry the same batch after backoff and SHALL NOT commit, until `BatchOptions.MaxAttempts` or `BatchOptions.RetryBudget` is reached (same rule and default as in "Consumer never commits past an unhandled record"), after which the whole batch goes to the DLQ.

#### Scenario: Transient batch failure is retried without commit
- **WHEN** h fails transiently once and then succeeds
- **THEN** h sees the same records twice and offsets are committed only after the success
- **VERIFIED BY**: `packages/go/pkg/consume` `TestBatchRetriesWithoutCommit`

#### Scenario: Permanent batch failure goes to the DLQ
- **WHEN** h returns `Permanent(err)`
- **THEN** every record is on the DLQ with `error` and `source-topic` headers and the batch is committed
- **VERIFIED BY**: `TestBatchPermanentGoesToDLQ`

#### Scenario: A poison batch is dead-lettered after the attempt limit
- **WHEN** h keeps failing with a non-Permanent error
- **THEN** after `MaxAttempts` tries the batch is on the DLQ and committed
- **VERIFIED BY**: `TestPoisonBatchGoesToDLQAfterMaxAttempts`

#### Scenario: The attempt limit has a default
- **WHEN** `BatchOptions.MaxAttempts` and `BatchOptions.RetryBudget` are zero
- **THEN** the default is no attempt limit and a retry window of `consume.DefaultRetryBudget`
- **VERIFIED BY**: `packages/go/pkg/consume/loop_test.go` `TestBatchDefaultRetryBudget`

## REMOVED Requirements

### Requirement: Outbox rows publish in order and carry headers
**Reason**: `SchemaSQL` only creates a table, so the scenario of an upgrade from v0.2.1 is gone.
**Migration**: Replaced by "Outbox rows publish in aggregate order with headers".
