## MODIFIED Requirements

### Requirement: Settings come from the SDK groups, ENV is required and strict environments require secrets

`config.Load` SHALL bind `Settings` from the environment through the SDK, SHALL fail when `ENV` is unset or empty, SHALL require `KAFKA_BROKERS` and `LOG_KEY_FP_SECRET` when `ENV` is staging, stage, prod or production, SHALL fill `localhost:9092` and a documented local secret otherwise, SHALL read shutdown timing from `SHUTDOWN_GRACE` and `SHUTDOWN_DRAIN_DELAY` as Go durations, SHALL also require `GA4_API_SECRET`, `GA4_MEASUREMENT_ID` and `GA4_EXPORT_DATASET` when `ENV` is strict, SHALL accept `OTEL_SERVICE_NAME`, and SHALL keep every existing cross-field validation of ports, batch size, tracking thresholds, the DuckDB path and GA4 settings.

#### Scenario: ENV is required
- **WHEN** `Load` runs with `ENV` unset
- **THEN** it returns an error naming `ENV`
- **VERIFIED BY**: `analytics` `internal/config` `TestLoadRequiresENV`

#### Scenario: A strict ENV requires the broker address
- **WHEN** `Load` runs with `ENV=prod` and `KAFKA_BROKERS` unset
- **THEN** it returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: A strict ENV requires the key fingerprint secret
- **WHEN** `Load` runs with `ENV=staging` and `LOG_KEY_FP_SECRET` unset
- **THEN** it returns an error naming `LOG_KEY_FP_SECRET`
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRequiresLogKeyFPSecret`

#### Scenario: A local ENV fills the defaults
- **WHEN** `Load` runs with `ENV=local` and neither `KAFKA_BROKERS` nor `LOG_KEY_FP_SECRET` set
- **THEN** `Kafka.Brokers` is `localhost:9092` and the secret is non-empty
- **VERIFIED BY**: `analytics` `internal/config` `TestLocalEnvFillsBrokerAndSecretDefaults`

#### Scenario: Shutdown timing is a Go duration
- **WHEN** `Load` runs with `SHUTDOWN_GRACE=15s`, `SHUTDOWN_DRAIN_DELAY=2s` and a stale `SHUTDOWN_GRACE_SECONDS=99`
- **THEN** `ShutdownGrace` is 15 s, `DrainDelay` is 2 s and the stale key has no effect
- **VERIFIED BY**: `analytics` `internal/config` `TestShutdownTimingIsGoDuration`

#### Scenario: A non-positive batch size is rejected
- **WHEN** `Load` runs with `BATCH_MAX_SIZE=0`
- **THEN** it returns an error naming `BATCH_MAX_SIZE`
- **VERIFIED BY**: `analytics` `internal/config` `TestValidateRejectsNonPositiveBatchSize`

#### Scenario: A missing DuckDB path is rejected
- **WHEN** `Load` runs with `DUCKDB_PATH` set to an empty string
- **THEN** it returns an error naming `DUCKDB_PATH`
- **VERIFIED BY**: `analytics` `internal/config` `TestValidateRejectsEmptyDuckDBPath`

#### Scenario: A strict ENV requires the GA4 relay credentials
- **WHEN** `Load` runs with `ENV=prod` and `GA4_API_SECRET` or `GA4_MEASUREMENT_ID` unset
- **THEN** it returns an error naming the unset key
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRequiresGA4Credentials`

#### Scenario: A strict ENV requires the GA4 export dataset
- **WHEN** `Load` runs with `ENV=staging` and `GA4_EXPORT_DATASET` unset
- **THEN** it returns an error naming `GA4_EXPORT_DATASET`, while the same settings under `ENV=local` load without error
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRequiresGA4ExportDataset`

#### Scenario: OTEL_SERVICE_NAME is an accepted key
- **WHEN** `Load` runs with `OTEL_SERVICE_NAME=analytics-eu`
- **THEN** `OTel.ServiceName` is `analytics-eu` and `.env.example` declares `OTEL_SERVICE_NAME`
- **VERIFIED BY**: `analytics` `internal/config` `TestOTelServiceNameIsAcceptedKey`

#### Scenario: .env.example documents exactly the declared keys
- **WHEN** `TestEnvExampleInSync` compares `.env.example` with the keys declared by `Settings`
- **THEN** it reports no missing and no stale key
- **VERIFIED BY**: `analytics` `internal/config` `TestEnvExampleInSync`

## REMOVED Requirements

### Requirement: Readiness reflects the warehouse only, liveness reflects the process, shutdown drains first

**Reason**: The two scenarios for a warehouse other than DuckDB describe a mode that no longer exists.

**Migration**: Replaced by "Readiness follows DuckDB, liveness reflects the process, shutdown drains first" in this capability, with the scenarios about DuckDB unchanged.

## ADDED Requirements

### Requirement: Readiness follows DuckDB, liveness reflects the process, shutdown drains first

The consumer SHALL serve `grpc.health.v1.Health` with an overall status that is NOT_SERVING while the DuckDB ping fails, and a `liveness` service that is SERVING independently of it until shutdown. The process also answers the query RPCs of the gateway, so Kafka SHALL NOT be a readiness check: no Kafka check is registered, and a broker outage SHALL leave the overall status unchanged. WHEN the process receives a stop signal, THE SYSTEM SHALL set the overall and `liveness` status to NOT_SERVING before the gRPC server stops, SHALL stop the Kafka workers only after the server has stopped, and SHALL close the warehouse after the workers.

#### Scenario: A warehouse outage flips readiness and not liveness
- **WHEN** the DuckDB ping check returns an error
- **THEN** the overall health status becomes NOT_SERVING within one health interval plus 1 s (6 s with `healthx.DefaultInterval`; the test injects a 200 ms interval through the `app` test seam and asserts NOT_SERVING within 1.2 s) and `liveness` stays SERVING
- **VERIFIED BY**: `analytics` `internal/app` `TestWarehouseOutageFlipsReadinessNotLiveness`

#### Scenario: A Kafka outage does not flip readiness
- **WHEN** the consumer runs with `KAFKA_BROKERS` pointing at a closed port and the DuckDB ping succeeds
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
