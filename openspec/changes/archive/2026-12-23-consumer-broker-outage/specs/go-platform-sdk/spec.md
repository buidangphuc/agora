## ADDED Requirements

### Requirement: Consumers outlast a broker outage

`consume.Consumer` and `consume.BatchConsumer` SHALL retry an offset commit or a DLQ produce that fails with a transient broker error, with exponential backoff from `BaseBackoff` to `MaxBackoff`, until it succeeds or the run context ends. A transient broker error is a network error, a timeout, a retriable Kafka error, or a produce that ended on its delivery timeout, its retries or a full buffer. During the retry the handler SHALL NOT run again, no further record SHALL be polled and rebalances SHALL stay blocked. A commit that fails because the member lost its group generation SHALL be dropped, so the records are redelivered. A commit that fails because a topic does not exist SHALL be retried for 20 s and then be logged at ERROR and dropped, so the other topics of the consumer go on; a DLQ produce to a missing topic SHALL have no such limit. Each failed attempt SHALL be logged, at WARN up to the tenth and at ERROR after it. `Run` SHALL return only when the context ends, the client is closed, or a commit or DLQ produce fails with an error that is not transient. `Check(ctx) error` on both consumers SHALL return an error while such a write is failing, for 30 s after a fetch error other than a lost generation, and when no broker answers a ping, and SHALL return nil otherwise.

#### Scenario: The broker stops between handling and commit
- **WHEN** a consumer or a batch consumer has handled a record and the broker stops before the offset is committed, for longer than one commit attempt may take
- **THEN** `Run` does not return, `Check` fails during the outage, and after the broker is back the offset is committed, the next record is handled and `Check` passes
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestBrokerStoppedBetweenHandlingAndCommit`

#### Scenario: A commit retry does not run the handler again
- **WHEN** the commit of a fetch fails twice with a transient broker error and then succeeds
- **THEN** the same offsets are sent three times with a doubling delay, the handler ran once per record, and rebalances are allowed only after the commit
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestTransientCommitErrorIsRetriedWithoutHandlingAgain`

#### Scenario: A transient dead-letter failure is retried
- **WHEN** a record fails permanently and the DLQ produce times out twice before it succeeds
- **THEN** the record is on the DLQ once, its offset is committed and `Run` goes on
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestTransientDeadLetterErrorIsRetried`

#### Scenario: Shutdown ends a commit retry
- **WHEN** the context ends while a commit is retried
- **THEN** `Run` returns nil and rebalances are allowed
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestContextEndStopsTheCommitRetry`

#### Scenario: An error that no retry can fix ends the consumer
- **WHEN** a commit or a DLQ produce fails with an authorization error, an oversized record or a closed client
- **THEN** `Run` returns that error at the first attempt
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestErrorsNoRetryCanFixStayFatal`

#### Scenario: A broker outage while idle is reported and survived
- **WHEN** the broker stops while the consumer waits for records
- **THEN** `Check` fails, `Run` goes on without a busy loop, and a record produced after the outage is handled and committed
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestBrokerStoppedWhileIdle`

#### Scenario: Check reports a failing fetch but not a rebalance
- **WHEN** a poll reports an authorization error, or a lost generation
- **THEN** `Check` fails for 30 s after the authorization error and passes after the lost generation
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestCheckReportsBrokerState`

#### Scenario: A commit for a deleted topic does not block the other topics
- **WHEN** a consumer reads two topics and one of them is deleted between handling and commit
- **THEN** the commit for the deleted topic is given up after 20 s, `Run` does not return, and records of the other topic are handled and committed
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestCommitForADeletedTopicIsDropped`

#### Scenario: A commit for an unknown topic is retried for a bounded time
- **WHEN** every commit fails with an unknown topic error, or only the first two do
- **THEN** in the first case the commit is dropped after 20 s of the consumer's clock with one ERROR record and `Check` passes, and in the second the third commit succeeds
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestCommitForAnUnknownTopicIsRetriedForABoundedTime`

#### Scenario: A write that keeps failing is logged at ERROR
- **WHEN** a commit fails 12 times with a transient broker error and then succeeds
- **THEN** the first 10 failures are logged at WARN and the last 2 at ERROR
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestLastingWriteFailureIsLoggedAtError`

## MODIFIED Requirements

### Requirement: Consumer never commits past an unhandled record

`consume.Consumer` SHALL be a lifecycle component reading a consumer group with manual commits. For each record it SHALL call the handler. A handler error that is not wrapped with `consume.Permanent` SHALL be retried with exponential backoff starting at `BaseBackoff` (default 100 ms), doubling up to `MaxBackoff` (default 30 s). Retrying SHALL stop when `MaxAttempts` handler calls were made (when `MaxAttempts` is positive) or when the time since the record's first failure plus the next backoff would exceed `RetryBudget` (when `RetryBudget` is positive), whichever comes first. When both `MaxAttempts` and `RetryBudget` are zero, `RetryBudget` SHALL default to `consume.DefaultRetryBudget` (5 minutes) with no attempt limit. When `MaxAttempts` is positive and `RetryBudget` is zero, only the attempt limit SHALL apply. `consume.BatchConsumer` SHALL apply the same rule to a batch. A record whose handling finally fails SHALL be produced to `DLQTopic`, carrying the original key, value and headers plus `error` and `source-topic` headers, before its offset is committed. If the DLQ produce fails with an error that is not a transient broker error, `Run` SHALL return an error without committing that record; a transient one is retried (see "Consumers outlast a broker outage").

#### Scenario: Poison record goes to the DLQ and the offset moves on
- **WHEN** the handler returns `consume.Permanent(err)` for one record
- **THEN** the record is on the DLQ topic with an `error` header, it is not retried, and the next record is handled
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestPermanentErrorGoesToDLQ` (testkit Redpanda)

#### Scenario: DLQ failure stops without committing
- **WHEN** handling fails and the DLQ produce also fails with an error that is not a transient broker error
- **THEN** `Run` returns an error and, after restart, the same record is delivered again
- **VERIFIED BY**: `TestDLQFailureDoesNotCommit`

#### Scenario: A transient failure shorter than the budget is not dead-lettered
- **WHEN** a consumer built with zero `MaxAttempts` and zero `RetryBudget` handles a record whose handler fails with a plain error for 2 minutes of the consumer's clock and then succeeds
- **THEN** the record is handled, nothing is produced to the DLQ topic, and the delays between attempts never exceed 30 s
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestDefaultBudgetOutlastsTransientFailure`

#### Scenario: A failure longer than the budget is dead-lettered
- **WHEN** the same consumer handles a record whose handler keeps failing with a plain error
- **THEN** the record is produced to the DLQ topic once no further attempt fits in 5 minutes since its first failure, and the next record is handled
- **VERIFIED BY**: `TestBudgetExhaustionDeadLetters`

#### Scenario: An explicit attempt limit keeps the old behaviour
- **WHEN** a consumer built with `MaxAttempts: 3` and zero `RetryBudget` handles a record whose handler keeps failing
- **THEN** the handler is called exactly 3 times and the record is dead-lettered
- **VERIFIED BY**: `TestExplicitMaxAttemptsIgnoresDefaultBudget`

#### Scenario: Attempt limit and budget together stop at the first reached
- **WHEN** a consumer built with `MaxAttempts: 1000` and `RetryBudget: 1s` handles a record whose handler keeps failing
- **THEN** the record is dead-lettered after fewer than 1000 attempts
- **VERIFIED BY**: `TestBudgetWinsOverLargeAttemptLimit`

#### Scenario: A batch follows the same budget
- **WHEN** a `BatchConsumer` built with zero `MaxAttempts` and zero `RetryBudget` gets a batch whose handler fails for 2 minutes of its clock and then succeeds
- **THEN** the batch is handled and nothing is dead-lettered
- **VERIFIED BY**: `TestBatchDefaultBudgetOutlastsTransientFailure`
