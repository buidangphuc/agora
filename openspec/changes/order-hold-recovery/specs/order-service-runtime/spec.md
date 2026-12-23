## MODIFIED Requirements

### Requirement: Sweeps run as lifecycle components and stop with the server

The reservation sweep, the flash release sweep (flash releases owed by cancelled orders) and the lifecycle sweep (payment reminders and unpaid-order expiry) SHALL run as separate `lifecycle.Every` components in every ENV, the first two at `RESERVATION_SWEEP_INTERVAL` and the last at `LIFECYCLE_SWEEP_INTERVAL`, and the outbox purge SHALL run as a fourth `lifecycle.Every` component every hour (fixed, not configurable). A sweep that fails SHALL be retried on the next tick. On shutdown the gRPC server SHALL stop first, then the relayer, consumers, sweeps and purge, then the Kafka clients and the pool.

#### Scenario: Each tick drives one lifecycle sweep
- **WHEN** the lifecycle component runs with a 1 ms interval against a recording sweeper for 3 ticks
- **THEN** `SweepLifecycle` is called at least 3 times with non-zero instants
- **VERIFIED BY**: team-order `internal/app` `TestRunLifecycleSweeper_TicksCallSweepLifecycle_OrderUnpaidPastDeadlineIsCancelled`

#### Scenario: A failing reservation sweep is retried on the next tick
- **WHEN** `SweepExpiredReservations` fails on the first tick and succeeds on the second
- **THEN** the component is still running after the first tick and the second tick releases the expired reservation
- **VERIFIED BY**: team-order `internal/app` `TestReservationSweepRetriesAfterFailure`

#### Scenario: Shutdown stops the server before the dependents
- **WHEN** the lifecycle receives cancellation while the relayer, consumers and sweeps run
- **THEN** the gRPC server's stop completes before the relayer, the two consumers, the three sweeps and the purge return, and the Kafka clients and the pool are closed last
- **VERIFIED BY**: team-order `internal/app` `TestShutdownStopsServerBeforeDependents`
