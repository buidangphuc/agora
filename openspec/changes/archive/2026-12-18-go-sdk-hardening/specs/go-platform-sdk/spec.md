## MODIFIED Requirements

### Requirement: Consumer never commits past an unhandled record

`consume.Consumer` SHALL be a lifecycle component reading a consumer group with manual commits. For each record it SHALL call the handler. A handler error that is not wrapped with `consume.Permanent` SHALL be retried with exponential backoff starting at `BaseBackoff` (default 100 ms), doubling up to `MaxBackoff` (default 30 s). Retrying SHALL stop when `MaxAttempts` handler calls were made (when `MaxAttempts` is positive) or when the time since the record's first failure plus the next backoff would exceed `RetryBudget` (when `RetryBudget` is positive), whichever comes first. When both `MaxAttempts` and `RetryBudget` are zero, `RetryBudget` SHALL default to `consume.DefaultRetryBudget` (5 minutes) with no attempt limit. When `MaxAttempts` is positive and `RetryBudget` is zero, only the attempt limit SHALL apply. `consume.BatchConsumer` SHALL apply the same rule to a batch. A record whose handling finally fails SHALL be produced to `DLQTopic`, carrying the original key, value and headers plus `error` and `source-topic` headers, before its offset is committed. If the DLQ produce fails, `Run` SHALL return an error without committing that record.

#### Scenario: Poison record goes to the DLQ and the offset moves on
- **WHEN** the handler returns `consume.Permanent(err)` for one record
- **THEN** the record is on the DLQ topic with an `error` header, it is not retried, and the next record is handled
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestPermanentErrorGoesToDLQ` (testkit Redpanda)

#### Scenario: DLQ failure stops without committing
- **WHEN** handling fails and the DLQ produce also fails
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

### Requirement: Error rules are ordered and can fix the client message

`grpcx.ErrorTable` SHALL be an ordered list built with `grpcx.NewErrorTable(rules ...grpcx.Rule) (ErrorTable, error)`, which SHALL return an error for a rule with a nil `Target` or with `codes.OK`, where `Rule{Target error; Code codes.Code; Message string}`. `grpcx.Status` SHALL evaluate in this order: (1) an error that itself is a gRPC status with a code other than `Unknown` (the error value implements `GRPCStatus`, not merely wraps one) is returned unchanged; (2) `context.Canceled` and `context.DeadlineExceeded` map to `Canceled` and `DeadlineExceeded` and are logged at Info; (3) the first rule whose Target matches with `errors.Is` wins, so the order is the precedence; a matching rule with a Message SHALL use it as the status message, and an empty Message SHALL send `Target.Error()`, never the wrapped chain; (4) a Postgres unique violation `23505` maps to `AlreadyExists`; (5) an error that wraps a gRPC status SHALL be reported with that status's code and a fixed message when the code is `NotFound`, `InvalidArgument`, `FailedPrecondition`, `AlreadyExists`, `ResourceExhausted`, `Unavailable`, `DeadlineExceeded` or `Canceled`, and SHALL be logged at Warn with the full error; (6) every other error, including a wrapped status with any other code, becomes `Internal` with the fixed internal message and is logged at Error. No status produced by steps 2 to 6 SHALL contain text from the wrapped chain.

#### Scenario: Rule message replaces wrapped error text
- **WHEN** `fmt.Errorf("listing 7: %w", ErrNotFound)` matches `Rule{Target: ErrNotFound, Code: NotFound, Message: "not_found"}`
- **THEN** the status is NotFound with message `not_found`
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestStatusUsesRuleMessage`

#### Scenario: A rule without message sends the sentinel text, not the chain
- **WHEN** the same error matches `Rule{Target: ErrNotFound, Code: NotFound}`
- **THEN** the message is the sentinel's own text, not `listing 7: ...`
- **VERIFIED BY**: `TestStatusDefaultsToSentinelText`

#### Scenario: The first matching rule wins
- **WHEN** an error matches two rules of one table
- **THEN** the status carries the code of the rule listed first, on every call
- **VERIFIED BY**: `TestStatusFirstMatchingRuleWins`

#### Scenario: Context errors are not internal errors
- **WHEN** the error is `context.Canceled` or wraps `context.DeadlineExceeded`
- **THEN** the status is Canceled or DeadlineExceeded and nothing is logged at error level
- **VERIFIED BY**: `TestStatusMapsContextErrorsWithoutErrorLog`

#### Scenario: Bad rules are rejected
- **WHEN** `NewErrorTable` receives a rule with a nil `Target` or with `codes.OK`
- **THEN** it returns an error
- **VERIFIED BY**: `TestNewErrorTableRejectsBadRules`

#### Scenario: A direct status passes unchanged
- **WHEN** the error is `status.Error(codes.PermissionDenied, "forbidden")` itself
- **THEN** `Status` returns it unchanged
- **VERIFIED BY**: `TestStatusPassesDirectStatusUnchanged`

#### Scenario: A wrapped upstream status keeps a safe code and loses its text
- **WHEN** the error is `fmt.Errorf("get listing 7 from domain at 10.0.0.5:50051: %w", status.Error(codes.NotFound, "listing 7 not found in shard 3"))`
- **THEN** the status is NotFound with the message `not found`, and neither `10.0.0.5` nor `shard 3` appears in it
- **VERIFIED BY**: `TestStatusSanitisesWrappedSafeCode`

#### Scenario: A wrapped upstream status with an unsafe code becomes Internal
- **WHEN** the error wraps `status.Error(codes.PermissionDenied, "service principal lacks listing.read")`
- **THEN** the status is Internal with the fixed internal message and the error is logged at error level
- **VERIFIED BY**: `TestStatusHidesWrappedUnsafeCode`

#### Scenario: A table rule takes precedence over a wrapped status
- **WHEN** the error wraps both `ErrNotFound` and `status.Error(codes.Unavailable, "dial tcp")`, and the table has `Rule{Target: ErrNotFound, Code: NotFound, Message: "not_found"}`
- **THEN** the status is NotFound with message `not_found`
- **VERIFIED BY**: `TestStatusRuleBeatsWrappedStatus`

## ADDED Requirements

### Requirement: Consumer handler panics are contained

A panic raised by a `consume.Handler` or `consume.BatchHandler` SHALL be recovered by the consumer, logged at Error with the panic value and stack, and treated as a `consume.Permanent` failure of that record or batch: the record or batch SHALL be dead-lettered without retry and the consumer SHALL go on with the next one. The log line and the dead-letter `error` header SHALL NOT contain the raw record key.

#### Scenario: A panicking record is dead-lettered and the consumer continues
- **WHEN** the handler panics on one record and succeeds on the next
- **THEN** the first record is on the DLQ topic with an `error` header that mentions a panic, the handler was called once for it, and the next record is handled
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestHandlerPanicIsDeadLettered`

#### Scenario: A panicking batch is dead-lettered
- **WHEN** a batch handler panics
- **THEN** every record of the batch is on the DLQ topic and `Run` keeps polling
- **VERIFIED BY**: `TestBatchHandlerPanicIsDeadLettered`

### Requirement: Dead-lettered records can be redriven

`consume.Redrive(ctx, client, producer, opts)` SHALL read a dead-letter topic with a consumer-group client and republish each record to the topic named by its `dlq-source-topic` header, or to `RedriveOptions.TargetTopic` when set, with the original key, value and headers except those starting with `dlq-`. It SHALL commit a record's offset only after its republish succeeded. It SHALL stop when it has reached the end offsets the dead-letter topic had when it started, when `RedriveOptions.Max` records were republished (when positive), or when ctx ends, and SHALL return a `RedriveReport{Read, Republished, Skipped int}`. With `RedriveOptions.DryRun` it SHALL republish and commit nothing and report what it would do. A record without a source-topic header and without `TargetTopic` SHALL be counted as skipped and its offset committed. Logs SHALL carry key fingerprints, never raw keys. The command `cmd/dlq-redrive` SHALL wrap it with the flags `-dlq-topic` (required), `-group` (default `<dlq-topic>.redrive`), `-target-topic`, `-max` and `-dry-run`, read brokers through `config.Kafka`, and exit non-zero on error.

#### Scenario: Dead-lettered records return to their source topic
- **WHEN** two records were dead-lettered from topic `orders` and `Redrive` runs on the dead-letter topic
- **THEN** both are on `orders` with their original key and value and no `dlq-` header, the report says Read 2, Republished 2, and a second run republishes nothing
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/consume` `TestRedriveReturnsRecordsToSourceTopic` (testkit Redpanda)

#### Scenario: Dry run changes nothing
- **WHEN** `Redrive` runs with `DryRun: true`
- **THEN** the report counts the records, nothing is produced, and a later real run still republishes them
- **VERIFIED BY**: `TestRedriveDryRunCommitsNothing`

#### Scenario: A failed republish is not committed
- **WHEN** the producer fails on a record
- **THEN** `Redrive` returns an error and a later run reads that record again
- **VERIFIED BY**: `TestRedriveDoesNotCommitFailedPublish`

#### Scenario: A record without a source topic is skipped
- **WHEN** a record on the dead-letter topic has no `dlq-source-topic` header and no `TargetTopic` is set
- **THEN** it is counted as Skipped and not republished
- **VERIFIED BY**: `TestRedriveSkipsRecordWithoutSource`

### Requirement: Periodic tasks and components survive panics in order

A panic in the function given to `lifecycle.Every` SHALL be recovered, logged at Error with the panic value and stack, and the task SHALL run again at the next tick. A panic in a component's `Run` passed to `lifecycle.Run` SHALL be recovered and treated as that component returning an error that names the panic, so the shutdown hooks and closers run and `lifecycle.Run` returns the error.

#### Scenario: A panicking periodic task keeps ticking
- **WHEN** the function given to `Every` panics on its first call and succeeds afterwards
- **THEN** it is called again at the next tick and the component does not exit
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/lifecycle` `TestEveryRecoversPanicAndKeepsTicking`

#### Scenario: A panicking component shuts the service down in order
- **WHEN** one of two components panics in `Run`
- **THEN** `lifecycle.Run` returns an error that mentions the panic, the other component's context is cancelled and the closers ran
- **VERIFIED BY**: `TestRunConvertsComponentPanicToError`

### Requirement: Outbox backlog is exported as a gauge

`outbox.Store.RegisterMetrics(meter)` SHALL register an OpenTelemetry observable int64 gauge named `outbox.rows` that reports `Store.Stats` as three points with the attribute `state` set to `pending`, `backing_off` and `parked`, and SHALL return a registration that can be unregistered. `outbox.Relayer.Run` SHALL register it at start on `Options.Meter`, or on the global meter provider when `Options.Meter` is nil, and unregister it when `Run` returns. A registration or stats error SHALL be logged at Warn and SHALL NOT stop the relayer.

#### Scenario: A parked row shows up in the gauge
- **WHEN** one row is parked and one is pending, and the meter is collected
- **THEN** `outbox.rows` reports 1 for `state=parked` and 1 for `state=pending`
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/outbox` `TestRowsGaugeReportsParkedAndPending` (testkit Postgres)

#### Scenario: The relayer registers and unregisters the gauge
- **WHEN** `Relayer.Run` is started with a test meter and then its context is cancelled
- **THEN** the gauge is collectable while it runs and absent after `Run` returns
- **VERIFIED BY**: `TestRelayerRegistersRowsGauge`

#### Scenario: A stats failure skips the collection without an error
- **WHEN** the gauge is registered and `Store.Stats` fails because the pool is closed, and the meter is collected
- **THEN** the collection returns no error, reports no `outbox.rows` point, and one record is logged at Warn
- **VERIFIED BY**: `TestRowsGaugeSkipsCollectionOnStatsError`

### Requirement: Unknown environments are rejected at load

`config.Runtime.Validate` SHALL return an error for an `ENV` that is empty or that is neither local (`local`, `test`) nor strict (`staging`, `stage`, `prod`, `production`, matched as `IsStrict` matches them). The error SHALL name the rejected value and the accepted values.

#### Scenario: A mistyped environment fails the load
- **WHEN** a struct embedding `config.Runtime` is loaded with `ENV=prd`
- **THEN** `Load` returns an error that contains `prd` and `production`
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/config` `TestRuntimeRejectsUnknownEnv`

#### Scenario: Every known environment loads
- **WHEN** it is loaded with each of `local`, `test`, `staging`, `stage`, `prod`, `production`
- **THEN** `Load` returns no error from `Runtime.Validate`
- **VERIFIED BY**: `TestRuntimeAcceptsKnownEnvs`

### Requirement: The service template leaves time for closers

The Go service template SHALL pass `lifecycle.Options` a `ShutdownGrace` of the gRPC shutdown grace plus twice a `closeGrace` constant, and `CloseGrace: closeGrace`, so closers run after gRPC has drained.

#### Scenario: Template shutdown budget exceeds the gRPC drain
- **WHEN** the template's `internal/app/app.go` is read
- **THEN** its `lifecycle.Options` sets `ShutdownGrace` to `s.ShutdownGrace + 2*closeGrace` and sets `CloseGrace`
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestTemplateShutdownBudgetLeavesTimeForClosers`
