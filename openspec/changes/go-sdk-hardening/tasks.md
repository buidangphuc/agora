# Tasks: go-sdk-hardening

All paths are relative to `platform-core/packages/go-sdk/` unless they start with `platform-core/` or `openspec/`. Packets 1 to 5 are wave 1 and own disjoint files. Packet 6 is wave 2 and starts after wave 1 is merged.

Shared rules for every packet: tests first and seen failing; no comments added to code unless the surrounding file documents exported identifiers with godoc (then a godoc line on a new exported identifier is required by the linter); logs never carry raw record keys or user ids (use the existing fingerprint helpers); `go vet ./...` and `go tool golangci-lint run ./...` stay clean for the packages touched.

## 1. Consumer retry budget and panic containment

Owns: `pkg/consume/consume.go`, `pkg/consume/batch.go`, new `pkg/consume/retry.go`, new `pkg/consume/retry_test.go`, new `pkg/consume/panic_test.go`, and existing `pkg/consume/*_test.go` files only where a test asserted the old default of 5 attempts (not `redrive_test.go`).

Contract:
- `const DefaultRetryBudget = 5 * time.Minute`.
- `Options.RetryBudget time.Duration`, documented next to `MaxAttempts`.
- Defaults in `newConsumer` and the batch constructor: `MaxAttempts <= 0 && RetryBudget <= 0` gives `RetryBudget = DefaultRetryBudget` and no attempt limit; `MaxAttempts > 0 && RetryBudget <= 0` keeps the attempt limit only; a positive `RetryBudget` applies together with a positive `MaxAttempts`.
- Stop rule: after a failed attempt, dead-letter when the attempt limit is reached, or when `elapsed since the first failure + next backoff > RetryBudget`.
- Time is injectable for tests through unexported fields (a `now func() time.Time` and a sleep function) so no test waits in real time.
- A handler panic is recovered inside the call, logged at Error with `debug.Stack()`, and converted to `Permanent(fmt.Errorf("handler panic: %v", value))`; the panic value goes through the existing key scrubber before it reaches a log or the dead-letter header.
- The dead-letter log line states why retrying stopped (`permanent`, `attempts`, `budget`) and the number of attempts.
- Update the `Options.MaxPollRecords` doc comment: the worst case per poll is now bounded by the budget, and a member kicked for exceeding the rebalance timeout gets its records redelivered.

- [x] 1.1 Tests with an injected clock, in `retry_test.go`; verify `TestDefaultBudgetOutlastsTransientFailure`, `TestBudgetExhaustionDeadLetters`, `TestExplicitMaxAttemptsIgnoresDefaultBudget`, `TestBudgetWinsOverLargeAttemptLimit`, `TestBatchDefaultBudgetOutlastsTransientFailure`
- [x] 1.2 Tests in `panic_test.go`; verify `TestHandlerPanicIsDeadLettered`, `TestBatchHandlerPanicIsDeadLettered`
- [x] 1.3 Implement the retry rule once in `retry.go` and use it from both loops; verify the tests of 1.1
- [x] 1.4 Implement panic recovery in both loops; verify the tests of 1.2
- [x] 1.5 Existing consume tests stay green (`TestPermanentErrorGoesToDLQ`, `TestDLQFailureDoesNotCommit` and the rest of the package); verify `go test -race ./pkg/consume/...`

## 2. DLQ redrive

Owns: new `pkg/consume/redrive.go`, new `pkg/consume/redrive_test.go`, new `cmd/dlq-redrive/main.go`.

Contract:
- `type RedriveOptions struct { TargetTopic string; Max int; DryRun bool; Logger *slog.Logger; KeyFP *kafkax.Fingerprinter }`
- `type RedriveReport struct { Read, Republished, Skipped int }`
- `func Redrive(ctx context.Context, client *kgo.Client, producer DLQProducer, o RedriveOptions) (RedriveReport, error)`; `client` is a consumer-group client on the dead-letter topic built with `kafkax.NewConsumerClient` (auto-commit off, rebalance blocked on poll, so call `AllowRebalance` as `consume.go` does).
- End offsets are captured at start with `kadm` (already a dependency); the loop ends when every partition reached its captured end offset, when `Max` republished records is reached, or when ctx ends.
- Headers: copy all except those with the `dlq-` prefix; the target topic comes from `kafkax.HeaderDLQSourceTopic` unless `TargetTopic` is set.
- Commit after each successful republish batch, never before; a publish error returns the error with the report so far.
- Do not edit `consume.go`; unexported helpers there (`headerValue`, `orRandomFingerprinter`, the key scrubber) may be called, not changed.
- `cmd/dlq-redrive`: flags `-dlq-topic` (required), `-group` (default `<dlq-topic>.redrive`), `-target-topic`, `-max`, `-dry-run`; loads `config.Runtime` and `config.Kafka` with `config.Load`; prints the report as one JSON line on stdout; exit code 1 on error, 2 on bad flags.

- [x] 2.1 Tests on testkit Redpanda in `redrive_test.go`; verify `TestRedriveReturnsRecordsToSourceTopic`, `TestRedriveDryRunCommitsNothing`, `TestRedriveDoesNotCommitFailedPublish`, `TestRedriveSkipsRecordWithoutSource`
- [x] 2.2 Implement `Redrive`; verify the tests of 2.1
- [x] 2.3 `cmd/dlq-redrive/main.go`; verify `go build ./cmd/dlq-redrive` and `go vet ./cmd/...`

## 3. grpcx.Status sanitises wrapped upstream statuses

Owns: `pkg/grpcx/status.go` and the test file(s) in `pkg/grpcx` that hold the `TestStatus*` tests.

Contract:
- Direct status: `err` itself implements `interface{ GRPCStatus() *status.Status }` (type assertion on `err`, not `errors.As`, not `status.FromError`) and its code is not `Unknown`: returned unchanged.
- Evaluation order exactly as in the spec: direct status, context errors, table rules, Postgres `23505`, wrapped status, Internal.
- Wrapped status: found with `errors.As` on the `GRPCStatus` interface. Pass-through codes and their fixed messages: `NotFound` "not found", `InvalidArgument` "invalid argument", `FailedPrecondition` "failed precondition", `AlreadyExists` "already exists", `ResourceExhausted` "resource exhausted", `Unavailable` "unavailable", `DeadlineExceeded` "deadline exceeded", `Canceled` "canceled". Logged at Warn with the full error. Any other code: Internal with the existing `internalMessage`, logged at Error.
- Update the godoc of `Status` to state the new order.

- [x] 3.1 Tests; verify `TestStatusPassesDirectStatusUnchanged`, `TestStatusSanitisesWrappedSafeCode`, `TestStatusHidesWrappedUnsafeCode`, `TestStatusRuleBeatsWrappedStatus`
- [x] 3.2 Implement; verify the tests of 3.1 and the existing `TestStatusUsesRuleMessage`, `TestStatusDefaultsToSentinelText`, `TestStatusFirstMatchingRuleWins`, `TestStatusMapsContextErrorsWithoutErrorLog`, `TestNewErrorTableRejectsBadRules`
- [x] 3.3 Report, do not fix: grep the `team-*` services for handlers that return a wrapped upstream status with a code outside the pass-through set to a client (they will answer Internal after the bump); list `file:line` in the packet report

## 4. Panic recovery in lifecycle, ENV validation, template shutdown budget

Owns: `pkg/lifecycle/lifecycle.go` and `pkg/lifecycle/*_test.go`, `pkg/config/groups.go` and the `pkg/config` test file(s) that test `Runtime`, `platform-core/templates/_service-go/internal/app/app.go`, new `template_test.go` in the SDK root package (same package name as `release_test.go`; reuse its `readFile` helper, do not edit `release_test.go`).

Contract:
- `lifecycle.Every`: the tick recovers a panic, logs `lifecycle: periodic task panicked` at Error with the value and `debug.Stack()`, and the loop continues.
- `lifecycle.Run`: each component's `Run` is called through a wrapper that recovers a panic and returns `fmt.Errorf("lifecycle: component panicked: %v", value)`, logged at Error with the stack; the existing error path then shuts down in order.
- `Runtime.Validate`: accept only when `IsLocal()` or `IsStrict()`; otherwise an error naming the value and the accepted values `local, test, staging, stage, prod, production`.
- Template: add `const closeGrace = 2 * time.Second`; `ShutdownGrace: s.ShutdownGrace + 2*closeGrace`, `CloseGrace: closeGrace` (mirror `team-order/internal/app/app.go:39,259-260`).

- [x] 4.1 Tests; verify `TestEveryRecoversPanicAndKeepsTicking`, `TestRunConvertsComponentPanicToError`
- [x] 4.2 Tests; verify `TestRuntimeRejectsUnknownEnv`, `TestRuntimeAcceptsKnownEnvs`
- [x] 4.3 Test in `template_test.go`; verify `TestTemplateShutdownBudgetLeavesTimeForClosers`
- [x] 4.4 Implement the three changes; verify the tests of 4.1 to 4.3 and `go test -race ./pkg/lifecycle/... ./pkg/config/...`
- [x] 4.5 Report, do not fix: any Go test, compose file or manifest in the repo that sets `ENV` for a Go service to a value outside the accepted set

## 5. Outbox backlog gauge

Owns: new `pkg/outbox/metrics.go`, new `pkg/outbox/metrics_test.go`, `pkg/outbox/relayer.go`, `go.mod`, `go.sum` (the only packet that may change them).

Contract:
- `func (s *Store) RegisterMetrics(meter metric.Meter) (metric.Registration, error)`: one observable int64 gauge `outbox.rows`, unit `{row}`, attribute `state` in `pending`, `backing_off`, `parked`, filled from `Store.Stats` in the callback (`Stats.Pending` includes rows backing off; report `pending` as `Pending - BackingOff`).
- `Options.Meter metric.Meter` on the relayer; nil means `otel.GetMeterProvider().Meter("github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox")`.
- `Relayer.Run` registers at start and unregisters on return; a registration error or a `Stats` error in the callback is logged at Warn and does not stop the relayer.
- Tests collect with `sdkmetric.NewManualReader`.

- [x] 5.1 Tests on testkit Postgres; verify `TestRowsGaugeReportsParkedAndPending`, `TestRelayerRegistersRowsGauge`
- [x] 5.2 Implement; verify the tests of 5.1 and `go test -race ./pkg/outbox/...`
- [x] 5.3 Negative path: a `Stats` failure skips the collection; verify `TestRowsGaugeSkipsCollectionOnStatsError`

## 6. Release v1.1.0 (wave 2)

Owns: `CHANGELOG.md`, `README.md`, `release_test.go`, `docs_test.go`, `platform-core/FEATURES.yaml`.

- [x] 6.1 `release_test.go`: `TestReleaseVersionIsDocumented` expects `v1.1.0` (fix its stale failure message too); add `TestChangelogV110DescribesChanges` requiring `RetryBudget`, `dlq-redrive`, `outbox.rows`, `ENV` and the wrapped-status change in the first changelog section; keep the v1.0.2 test passing by reading its own section instead of the first one; verify `go test -run 'TestReleaseVersionIsDocumented|TestChangelog' .`
- [x] 6.2 `CHANGELOG.md`: add `## v1.0.3` (dependency bump only, from `git log` of the tag) if missing, then `## v1.1.0` with one line per change and the three breaking notes of `proposal.md`
- [x] 6.3 `README.md`: `Version: v1.1.0`; document `Options.RetryBudget` and how it combines with `MaxAttempts`, panic handling, `consume.Redrive` and `cmd/dlq-redrive` usage, the `grpcx.Status` order and pass-through codes, the `outbox.rows` gauge with an alert hint on `state=parked`, and the accepted `ENV` values
- [x] 6.4 `platform-core/FEATURES.yaml`: one `go-sdk.*` entry per new scenario of `specs/go-platform-sdk/spec.md`, `status: not-testable`, `notes` naming the unit test, same shape as the existing `go-sdk.*` entries
- [x] 6.5 Full SDK check; verify `GO_SDK_REQUIRE_DOCKER=1 make check` in `platform-core/packages/go-sdk`
