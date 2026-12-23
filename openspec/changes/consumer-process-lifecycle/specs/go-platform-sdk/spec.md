## MODIFIED Requirements

### Requirement: Health reflects dependency checks and drains on shutdown

`healthx.New(interval, logger) (*Health, error)` SHALL wrap the gRPC health server and SHALL return an error when interval is not positive. `Register(name, check func(ctx) error)` SHALL add checkers. `Run(ctx)` SHALL poll all checkers every interval, each bounded by the interval, and set the overall status to SERVING when all pass and NOT_SERVING when any fails. The overall status SHALL be NOT_SERVING from `New` until the first probe of `Run` has passed; with no checker registered that is as soon as `Run` starts. It SHALL log state transitions and the result of the first probe only. `Drain()` SHALL set NOT_SERVING permanently. `Health` SHALL also serve the health service name `liveness`, registered at `New` with status SERVING, which SHALL stay SERVING while the process runs regardless of any checker result and SHALL become NOT_SERVING only on `Drain()`. A service whose pod liveness probe names `liveness` is therefore never restarted because a dependency is down, while readiness (the overall `""` status) still follows the checks.

#### Scenario: A failing checker flips status
- **WHEN** a registered checker starts failing
- **THEN** within one interval the overall status is NOT_SERVING, and it returns to SERVING after the checker passes again
- **VERIFIED BY**: `packages/go/pkg/healthx` `TestCheckerFailureFlipsStatus`

#### Scenario: Drain wins over passing checks
- **WHEN** `Drain()` is called while all checkers pass
- **THEN** status stays NOT_SERVING
- **VERIFIED BY**: `TestDrainIsSticky`

#### Scenario: A hanging checker counts as failed
- **WHEN** a checker blocks longer than the interval
- **THEN** it is cancelled, the status becomes NOT_SERVING, and other checkers still run every interval
- **VERIFIED BY**: `TestHangingCheckerFailsWithoutBlocking`

#### Scenario: A non-positive interval is rejected
- **WHEN** `New` gets an interval of zero or less
- **THEN** it returns an error
- **VERIFIED BY**: `TestNewRejectsNonPositiveInterval`

#### Scenario: Liveness stays serving while a dependency is down
- **WHEN** a registered checker fails and one interval elapses, and a client calls `Check` for service `liveness` and for service `""`
- **THEN** `liveness` is SERVING and `""` is NOT_SERVING
- **VERIFIED BY**: `packages/go/pkg/healthx` `TestLivenessIgnoresCheckerFailure`

#### Scenario: Liveness is serving from construction
- **WHEN** `New` returns and no `Run` has started
- **THEN** a `Check` for service `liveness` returns SERVING
- **VERIFIED BY**: `TestLivenessServingBeforeRun`

#### Scenario: A hanging checker does not delay liveness
- **WHEN** a checker blocks longer than the interval and a client calls `Check` for service `liveness`
- **THEN** the call returns SERVING within 5 ms
- **VERIFIED BY**: `TestLivenessAnswersFastDuringHangingChecker`

#### Scenario: Drain turns liveness off
- **WHEN** `Drain()` is called while all checkers pass
- **THEN** a `Check` for service `liveness` returns NOT_SERVING
- **VERIFIED BY**: `TestDrainSetsLivenessNotServing`

#### Scenario: An unknown health service name is still rejected
- **WHEN** a client calls `Check` for service `no-such-service`
- **THEN** the call fails with `codes.NotFound`
- **VERIFIED BY**: `TestUnknownHealthServiceNotFound`

#### Scenario: Readiness waits for the first probe
- **WHEN** `New` has returned, and then `Run` executes its first probe while a checker has not answered yet
- **THEN** the overall status is NOT_SERVING and `liveness` is SERVING in both cases, and the overall status becomes SERVING once the checker passes
- **VERIFIED BY**: `packages/go/pkg/healthx` `TestReadinessIsNotServingUntilTheFirstProbePasses`

#### Scenario: A process without checks becomes ready
- **WHEN** `Run` starts and no checker is registered
- **THEN** the overall status becomes SERVING
- **VERIFIED BY**: `packages/go/pkg/healthx` `TestReadinessWithoutChecksIsServingAfterRunStarts`

#### Scenario: A failing first probe is logged once
- **WHEN** a checker fails from the first probe on
- **THEN** the failure is logged once over several probes
- **VERIFIED BY**: `packages/go/pkg/healthx` `TestFirstFailingProbeIsLoggedOnce`

### Requirement: Kafka clients are bounded and rebalance-safe

`kafkax.NewProducer` SHALL set a default `RecordDeliveryTimeout` of 30s that caller options can override. A group client from `kafkax.NewConsumerClient` SHALL use `kgo.BlockRebalanceOnPoll`; callers that poll it directly SHALL call `AllowRebalance` after committing each fetch. `kafkax.Closer(client)` SHALL return a lifecycle closer that allows rebalances, leaves the group and closes the client. It SHALL return when its context ends, or after `kafkax.CloseTimeout` (10 s) when the context has no earlier deadline, SHALL then cancel the requests of the client and SHALL return nil. Every service SHALL close its consumer clients with it. `kafkax.Checker(c)` SHALL return a health check that pings the brokers.

#### Scenario: The producer has a delivery timeout
- **WHEN** a producer is built without options
- **THEN** its record delivery timeout is 30s
- **VERIFIED BY**: `packages/go/pkg/kafkax` `TestProducerDefaultsRecordDeliveryTimeout`

#### Scenario: Group clients block rebalance on poll
- **WHEN** a group client is built
- **THEN** a rebalance cannot complete until `AllowRebalance` is called
- **VERIFIED BY**: `TestGroupConsumerClientBlocksRebalanceOnPoll`

#### Scenario: The health check reports the ping result
- **WHEN** the pinger succeeds and then fails
- **THEN** the checker returns nil, then that error
- **VERIFIED BY**: `TestCheckerReportsPingResult`

#### Scenario: Closing stops at the shutdown deadline while consumers join
- **WHEN** three consumers are joining their groups and a shutdown stack closes them with 200 ms left
- **THEN** the stack returns within that time plus 500 ms
- **VERIFIED BY**: `packages/go/pkg/kafkax` `TestCloserStopsAtTheDeadlineWhileConsumersJoin`

#### Scenario: Closing stops at the deadline when the broker hangs
- **WHEN** a group member is closed and the broker answers nothing, once with a deadline of 1 s and once without a deadline
- **THEN** the closer returns after 1 s and after 10 s, plus at most 500 ms, and the client is then closed
- **VERIFIED BY**: `packages/go/pkg/kafkax` `TestCloserStopsAtTheDeadlineWhenTheBrokerHangs`

#### Scenario: Closing leaves the group although a poll blocks rebalances
- **WHEN** a member that has polled a record and not allowed rebalances is closed
- **THEN** the closer returns before its deadline and the next member of the group receives the uncommitted record within 15 s
- **VERIFIED BY**: `packages/go/pkg/kafkax` `TestCloserLeavesTheGroupWhileAPollBlocksRebalances`
