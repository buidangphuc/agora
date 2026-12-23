## MODIFIED Requirements

### Requirement: Readiness reflects the warehouse only, liveness reflects the process, shutdown drains first

The consumer SHALL serve `grpc.health.v1.Health` with an overall status that is NOT_SERVING while the DuckDB ping fails, and a `liveness` service that is SERVING independently of it until shutdown. WHERE the warehouse is DuckDB the process also answers the query RPCs of the gateway, so Kafka SHALL NOT be a readiness check: no Kafka check is registered, and a broker outage SHALL leave the overall status unchanged. WHERE the warehouse is not DuckDB the process only consumes, and it SHALL register the `Check` of each of its consumers, so the overall status is NOT_SERVING while Kafka is unreachable. WHEN the process receives a stop signal, THE SYSTEM SHALL set the overall and `liveness` status to NOT_SERVING before the gRPC server stops, SHALL stop the Kafka workers only after the server has stopped, and SHALL close the warehouse after the workers.

#### Scenario: A warehouse outage flips readiness and not liveness
- **WHEN** the DuckDB ping check returns an error
- **THEN** the overall health status becomes NOT_SERVING within one health interval plus 1 s (6 s with `healthx.DefaultInterval`; the test injects a 200 ms interval through the `app` test seam and asserts NOT_SERVING within 1.2 s) and `liveness` stays SERVING
- **VERIFIED BY**: `analytics` `internal/app` `TestWarehouseOutageFlipsReadinessNotLiveness`

#### Scenario: A Kafka outage does not flip readiness
- **WHEN** the consumer runs on DuckDB with `KAFKA_BROKERS` pointing at a closed port and the DuckDB ping succeeds
- **THEN** the overall health status stays SERVING for 10 s (two health intervals) and the registered check names are exactly `duckdb`
- **VERIFIED BY**: `analytics` `internal/app` `TestKafkaOutageDoesNotFlipReadiness`

#### Scenario: Shutdown drains health before the server stops
- **WHEN** the run context is cancelled while a client holds a health watch
- **THEN** the watch receives NOT_SERVING for the overall service before the server stops
- **VERIFIED BY**: `analytics` `internal/app` `TestShutdownDrainsHealthBeforeServerStops`

#### Scenario: Workers outlive the server and flush on the way out
- **WHEN** the run context is cancelled while the batch consumer holds a fetched batch
- **THEN** the batch is written before the warehouse closer runs
- **VERIFIED BY**: `analytics` `internal/app` `TestWorkersStopAfterServerAndBeforeWarehouseClose`

#### Scenario: A BigQuery warehouse serves health only
- **WHEN** the consumer runs with `WAREHOUSE_DRIVER=bigquery` and a stub writer that is not a DuckDB writer
- **THEN** a call to `GetSellerFunnel` returns `Unimplemented` and the health service `liveness` answers SERVING
- **VERIFIED BY**: `analytics` `internal/app` `TestNonDuckDBWarehouseServesHealthOnly`

#### Scenario: A consumer without query RPCs is not ready while Kafka is down
- **WHEN** the consumer runs with a warehouse that is not DuckDB, the broker stops and later starts again
- **THEN** the overall status turns NOT_SERVING within 10 s and SERVING again within 60 s of the restart, and `liveness` stays SERVING
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app` `TestReadinessFollowsKafkaWhenNoQueryIsServed`

## ADDED Requirements

### Requirement: The GA4 relay serves only health, follows DuckDB and Kafka, and dead-letters through the SDK

The relay SHALL consume `analytics.events` and `order.events` through `consume.Consumer` in group `GA4_RELAY_CONSUMER_GROUP` when `GA4_API_SECRET` and `GA4_MEASUREMENT_ID` are both set. `Relay.Handle` SHALL return nil for a processed, ignored or already-sent record, SHALL return `consume.Permanent` after incrementing `ga4_relay_failed_total{reason}` for an undecodable envelope, an `OrderPaidEvent` without order id, a 4xx send error or exhausted retries, and SHALL return a non-permanent error for a ledger or mapping-store failure so the SDK retries it for a retry budget of 25 s counted from its first failure (`RetryBudget` 25 s, no `MaxAttempts`), after which the SDK dead-letters the record to `GA4_RELAY_DLQ_TOPIC` and commits, counting each failed attempt in `ga4_relay_failed_total{reason="store"}`, and SHALL set `MaxPollRecords` to 1 so a GA4 outage (up to 40 s on one record, which ends in `consume.Permanent` and is not retried by the consumer) and a ledger or mapping-store lookup outage (the first call of at most 5 s, the 25 s budget and the last call of at most 5 s, 35 s) each stay inside the 60 s group rebalance timeout. The 5 delivery attempts inside `Relay.Handle` are unchanged. An enabled relay only consumes, so it SHALL register the `Check` of both of its consumers beside its DuckDB check, and its overall health status SHALL be NOT_SERVING while Kafka is unreachable. A disabled relay SHALL register no check.

#### Scenario: A processed order returns nil
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` for `o1` with a mapped buyer and the GA4 stub answers 204
- **THEN** it returns nil and the ledger contains `o1`
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandleSentOrderReturnsNil`

#### Scenario: A permanent 4xx is dead-lettered by the SDK
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` for `o2` and the GA4 stub answers 400
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` (returned through `consume.Permanent`), `ga4_relay_failed_total{reason="4xx"}` increases by 1 and the ledger does not contain `o2`
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandle4xxIsPermanent`

#### Scenario: Exhausted retries are permanent
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` and the GA4 stub answers 503 for all 5 attempts
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` and `ga4_relay_failed_total{reason="exhausted"}` increases by 1
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandleExhaustedRetriesIsPermanent`

#### Scenario: An invalid envelope is permanent
- **WHEN** `Relay.Handle` receives a value that is not an `EventEnvelope`
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` and `ga4_relay_failed_total{reason="invalid"}` increases by 1
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandleInvalidEnvelopeIsPermanent`

#### Scenario: A ledger failure is transient
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` and the ledger lookup returns an error
- **THEN** it returns that error, it does not wrap `ga4relay.ErrDeadLetter` and the GA4 stub receives 0 requests
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandleLedgerFailureIsTransient`

#### Scenario: A mapping store failure is transient
- **WHEN** the analytics-events handler receives a consented tracking event and the mapping store returns an error
- **THEN** it returns that error and it does not wrap `ga4relay.ErrDeadLetter`
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestMappingStoreFailureIsTransient`

#### Scenario: A rejected paid order lands on the relay dead-letter topic
- **WHEN** an `OrderPaidEvent` is produced to `order.events` on a Redpanda broker, the relay runs against a GA4 stub answering 400 and a second valid order follows
- **THEN** the first record appears on `analytics.ga4-relay.dlq` within 30 s with header `dlq-source-topic=order.events` and the second order is sent once
- **VERIFIED BY**: `analytics` `internal/app` `TestRejectedOrderIsDeadLetteredAndNextOrderSent`

#### Scenario: A redelivered order is sent once
- **WHEN** `Relay.Handle` receives the same `OrderPaidEvent` for `o1` 3 times
- **THEN** the GA4 stub receives exactly 1 request
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestHandleRedeliveryIsIdempotent`

#### Scenario: The relay polls one record at a time
- **WHEN** the relay consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1, `RetryBudget` is 25 s with no `MaxAttempts`, one record handled at the worst case of 40 s fits the 60 s group rebalance timeout and a store outage on one record takes at most 35 s, under 60 s
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestRelayConsumerOptionsFitRebalanceBudget`

#### Scenario: The relay health reflects the relay DuckDB file only when enabled
- **WHEN** the relay is enabled and its DuckDB ping fails
- **THEN** the overall health status becomes NOT_SERVING within one health interval plus 1 s (the test injects a 200 ms interval and asserts within 1.2 s) and `liveness` stays SERVING
- **VERIFIED BY**: `analytics` `internal/app` `TestRelayReadinessFollowsDuckDBWhenEnabled`

#### Scenario: A Kafka outage makes the relay not ready
- **WHEN** the relay is enabled, the broker stops and later starts again
- **THEN** the overall status turns NOT_SERVING within 10 s and SERVING again within 60 s of the restart, and `liveness` stays SERVING
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app` `TestRelayReadinessFollowsKafka`

## REMOVED Requirements

### Requirement: The GA4 relay is a gRPC-health-only consumer that dead-letters through the SDK

**Reason**: the scenario "A Kafka outage does not flip relay readiness" no longer holds: a process that only consumes is not ready while Kafka is down.
**Migration**: Replaced by "The GA4 relay serves only health, follows DuckDB and Kafka, and dead-letters through the SDK", which keeps the other scenarios unchanged.
