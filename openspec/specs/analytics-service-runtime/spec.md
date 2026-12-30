# analytics-service-runtime Specification

## Purpose
Defines how the binaries of `analytics` start, load their settings, use their dependencies and run on mock data.

## Requirements

### Requirement: Binaries only call the composition root

Each binary (`consumer`, `ga4-relay`, `ga4import`) SHALL be a `main.go` that only loads settings and calls `internal/app` or `internal/ga4import`.

#### Scenario: A binary that imports a warehouse, query, events or franz-go package is not accepted
- **WHEN** the imports of `cmd/consumer/main.go`, `cmd/ga4-relay/main.go` and `cmd/ga4import/main.go` are listed
- **THEN** none imports `internal/warehouse`, `internal/query`, `internal/events` or franz-go
- **VERIFIED BY**: `analytics` `internal/app` `TestCmdMainsOnlyCallApp`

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

### Requirement: No dependency enable flag, no runtime fallback, reflection is opt-in

`analytics` SHALL NOT declare any `*_ENABLED` setting except `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, SHALL ignore a removed `KAFKA_ENABLED` value, SHALL NOT link any non-test `NewMemory*`, `NewInMemory*` or `Noop*` implementation into a binary, SHALL fail boot in every `ENV` when the warehouse cannot be opened, and SHALL serve gRPC reflection only when `GRPC_REFLECTION_ENABLED=true` and `ENV` is local or test.

#### Scenario: Only the allowed enable flags are declared
- **WHEN** the env keys declared by `Settings` are listed
- **THEN** the keys ending in `_ENABLED` are exactly `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `analytics` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: A removed KAFKA_ENABLED value is ignored
- **WHEN** `Load` runs with `KAFKA_ENABLED=false`
- **THEN** it succeeds and the settings expose no field that reads that value
- **VERIFIED BY**: `analytics` `internal/config` `TestRemovedKafkaEnabledIsIgnored`

#### Scenario: Binaries link no in-memory implementation
- **WHEN** the non-test files in the dependency set of the three binaries are scanned for declarations named `NewMemory*`, `NewInMemory*` or `Noop*`
- **THEN** the scan finds none
- **VERIFIED BY**: `analytics` `internal/app` `TestBinariesLinkNoInMemoryImplementation`

#### Scenario: An unopenable warehouse fails boot in a local ENV
- **WHEN** `RunConsumer` runs with `ENV=local` and `DUCKDB_PATH` inside a directory that does not exist
- **THEN** it returns an error that wraps `open warehouse` before any listener or consumer starts
- **VERIFIED BY**: `analytics` `internal/app` `TestBootFailsWhenWarehouseCannotOpen`

#### Scenario: Reflection setting defaults to off
- **WHEN** `Load` runs with `ENV=local` and `GRPC_REFLECTION_ENABLED` unset
- **THEN** `ReflectionEnabled` is false
- **VERIFIED BY**: `analytics` `internal/config` `TestReflectionDefaultsToOff`

#### Scenario: A server built from default settings does not serve reflection
- **WHEN** the query server is started from default settings and a client calls `grpc.reflection.v1.ServerReflection/ServerReflectionInfo`
- **THEN** the call returns `Unimplemented`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestReflectionOffByDefault`

#### Scenario: A strict ENV refuses reflection
- **WHEN** `Load` runs with `ENV=prod` and `GRPC_REFLECTION_ENABLED=true`
- **THEN** it returns an error naming `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRefusesReflection`

### Requirement: Mock data replaces only the outer GA4 export source

WHEN `MOCK_DATA` names `ga4export`, THE SYSTEM SHALL read the daily GA4 export from Parquet files in `GA4_EXPORT_FIXTURE_DIR` through the same importer, atomic `ga4_sessions` replace, import-run record and reconcile gauge as the BigQuery path, and SHALL log the active adapter once. `MOCK_DATA` SHALL be refused before any other validation when `ENV` is strict, an unknown adapter name SHALL be refused, and `GA4_EXPORT_SOURCE` SHALL have no effect.

#### Scenario: Mock data runs the real importer on fixtures
- **WHEN** `MOCK_DATA=ga4export` and `GA4_EXPORT_FIXTURE_DIR` holds `events_20260101.parquet` with 3 sessions and the trigger imports `2026-01-01`
- **THEN** `ga4_sessions` holds 3 rows for that date and one import run is recorded through the real importer
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestMockDataGA4ExportRunsRealImporterOnFixtures`

#### Scenario: A strict ENV refuses mock data before other validation
- **WHEN** `Load` runs with `ENV=prod`, `MOCK_DATA=ga4export` and an invalid `GA4_RECONCILE_MAX_DIFF_RATIO=-1`
- **THEN** the returned error names `MOCK_DATA` and ends before the ratio error is reported
- **VERIFIED BY**: `analytics` `internal/config` `TestStrictEnvRefusesMockDataBeforeValidation`

#### Scenario: An unknown mock adapter is refused
- **WHEN** the mock set is built from `MOCK_DATA=bigquery`
- **THEN** it returns an error naming `bigquery` and listing `ga4export`
- **VERIFIED BY**: `analytics` `internal/app` `TestUnknownMockAdapterRefused`

#### Scenario: Mock data without a fixture directory fails the import
- **WHEN** `MOCK_DATA=ga4export` and `GA4_EXPORT_FIXTURE_DIR` is empty and the trigger runs
- **THEN** the response is a 5xx whose body names `GA4_EXPORT_FIXTURE_DIR`
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestMockDataWithoutFixtureDirFailsNamingTheSetting`

#### Scenario: A fixture directory is ignored without mock data
- **WHEN** `MOCK_DATA` is unset, `GA4_EXPORT_FIXTURE_DIR` holds fixtures and `GA4_EXPORT_DATASET` is empty
- **THEN** the import returns 200 with 0 rows and `ga4_sessions` is unchanged
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestFixtureDirIgnoredWithoutMockData`

#### Scenario: The removed GA4_EXPORT_SOURCE has no effect
- **WHEN** `Load` runs with `GA4_EXPORT_SOURCE=fixture` and `MOCK_DATA` unset
- **THEN** the import source is BigQuery and the settings expose no field that reads that value
- **VERIFIED BY**: `analytics` `internal/config` `TestRemovedGA4ExportSourceIsIgnored`

### Requirement: Dead-letter copies of tracking records carry no ga_client_id without analytics consent

The `consume.DLQProducer` of the tracking and order consumer (`KAFKA_DLQ_TOPIC`) and of the GA4 relay consumer (`GA4_RELAY_DLQ_TOPIC`) SHALL be `events.NewRedactingDLQ`. WHEN a record whose envelope type is `platform.analytics.v1.TrackingEvent` is published to a dead-letter topic and its `consent.analytics` is false, `consent` is absent or `consent.version` is 0, negative or unknown, THE SYSTEM SHALL publish it with `ga_client_id` empty and every other field, the key, the headers and the topic unchanged; WHEN `consent.analytics` is true under a known version, THE SYSTEM SHALL publish the record unchanged; a record that is not a tracking envelope or whose value cannot be decoded SHALL be published unchanged; WHEN a tracking envelope's payload cannot be decoded or the redacted record cannot be re-encoded, THE SYSTEM SHALL publish it without that payload (key, headers, topic and the other envelope fields unchanged) and log a warning carrying only the key fingerprint.

#### Scenario: A dead-letter copy blanks the client id without consent
- **WHEN** the redacting producer receives a tracking record with `ga_client_id=123.456`, `consent.analytics=false`, a user id and a listing id
- **THEN** the published record decodes to a `TrackingEvent` with `ga_client_id` empty and the same user id, listing id, key and headers
- **VERIFIED BY**: `analytics` `internal/events` `TestRedactingDLQBlanksGAClientIDWithoutConsent`

#### Scenario: A dead-letter copy keeps the client id with consent
- **WHEN** the redacting producer receives a tracking record with `ga_client_id=123.456`, `consent.analytics=true` and `consent.version=1`
- **THEN** the published record is byte-identical to the input value
- **VERIFIED BY**: `analytics` `internal/events` `TestRedactingDLQKeepsGAClientIDWithConsent`

#### Scenario: Absent or version-0 consent is treated as denied
- **WHEN** the redacting producer receives a tracking record with `ga_client_id=123.456` and either no `consent` or `consent.analytics=true` with `consent.version=0`
- **THEN** the published record has `ga_client_id` empty in both cases
- **VERIFIED BY**: `analytics` `internal/events` `TestRedactingDLQTreatsMissingOrVersionZeroConsentAsDenied`

#### Scenario: An undecodable or non-tracking record is published unchanged
- **WHEN** the redacting producer receives a record whose value is not an `EventEnvelope`, and another record whose envelope type is an order event
- **THEN** both are published with the original value, and the publish error of the wrapped producer is returned unchanged
- **VERIFIED BY**: `analytics` `internal/events` `TestRedactingDLQPassesOtherRecordsUnchanged`

#### Scenario: A tracking record with an undecodable payload is published without its payload
- **WHEN** the redacting producer receives a tracking envelope whose payload bytes are not a valid `TrackingEvent` and contain `123.456`
- **THEN** the published record decodes to the same envelope with an empty payload, the same key and headers, and its value does not contain `123.456`
- **VERIFIED BY**: `analytics` `internal/events` `TestRedactingDLQDropsUndecodableTrackingPayload`

#### Scenario: A parked tracking batch on the broker carries no client id without consent
- **WHEN** a tracking record with `ga_client_id=123.456` and `consent.analytics=false` is produced to `analytics.events` on a Redpanda broker and the warehouse writer fails every write
- **THEN** the record appears on `analytics.events.dlq` within 30 s with the same key and `ga_client_id` empty
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonBatchDLQCarriesNoGAClientIDWithoutConsent`

#### Scenario: Both consumers are wired to the redacting producer
- **WHEN** the consumer and the relay composition roots are built
- **THEN** the dead-letter producer given to the main consumer and to the relay consumer is an `events.RedactingDLQ`
- **VERIFIED BY**: `analytics` `internal/app` `TestDLQProducersAreRedacting`

### Requirement: Consumer logs carry a keyed fingerprint and never the record key

Every `analytics` log line about a consumed record SHALL carry `key_fp`, computed with `kafkax.Fingerprinter` keyed by `LOG_KEY_FP_SECRET`, and SHALL NOT carry the raw key in any attribute or message, in the tracking, order, listing, engagement and GA4 relay consumers. Record keys written to a dead-letter topic SHALL be unchanged.

#### Scenario: A decode failure logs the fingerprint and not the key
- **WHEN** a corrupt record keyed `user-123` is handled by the batch handler with secret `s1`
- **THEN** the captured log output has `key_fp` equal to `Fingerprinter(s1).Of("user-123")` and contains no occurrence of `user-123`
- **VERIFIED BY**: `analytics` `internal/events` `TestNoConsumerLogContainsRawKey`

#### Scenario: The relay logs the fingerprint and not the buyer key
- **WHEN** the relay handles an invalid envelope keyed `buyer-9`
- **THEN** the captured log output has `key_fp` and contains no occurrence of `buyer-9`
- **VERIFIED BY**: `analytics` `internal/ga4relay` `TestRelayLogsNeverContainRawKey`

#### Scenario: An empty fingerprint secret is refused at boot
- **WHEN** the consumer fingerprinter is built from an empty secret
- **THEN** construction returns an error and no consumer starts
- **VERIFIED BY**: `analytics` `internal/app` `TestEmptyLogKeyFPSecretRefusesBoot`

### Requirement: The query service authorizes in each handler and does not leak internal errors

Each `AnalyticsQueryService` handler SHALL authorize before any repository call: seller RPCs (`GetSellerFunnel`, `GetRevenueBreakdown`, `GetDemandForecast`) SHALL return `Unauthenticated` for no or anonymous principal, SHALL allow a user whose id equals `seller_id` or a principal holding the exact permission `insight.view`, and SHALL return `PermissionDenied` otherwise; admin RPCs (`GetPlatformOrderSummary`, `ListRecentOrders`, `GetTrackingQualityReport`, `GetRecommendationPerformance`, `GetChannelFunnel`) SHALL require the exact permission `insight.view`. An error that is not a gRPC status or a mapped sentinel SHALL reach the caller as `Internal` with the message `internal error`; a context cancellation SHALL map to `Canceled` and a deadline to `DeadlineExceeded`. Clients SHALL NOT depend on the text of `PermissionDenied` and `Internal` errors, which changed from `insufficient_scope: missing "admin"` and driver-derived text to the SDK's `missing scope` and `internal error`; only the status code is contract.

#### Scenario: A seller reads their own funnel
- **WHEN** a user principal `s1` calls `GetSellerFunnel` for `seller_id=s1`
- **THEN** the response is the funnel and the repository is called once
- **VERIFIED BY**: `analytics` `internal/rpc` `TestSellerReadsOwnFunnel`

#### Scenario: A seller cannot read another seller's revenue
- **WHEN** a user principal `s1` calls `GetRevenueBreakdown` for `seller_id=s2`
- **THEN** the call returns `PermissionDenied` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestSellerCannotReadAnotherSellersRevenue`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** an anonymous principal calls `GetDemandForecast`
- **THEN** the call returns `Unauthenticated` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAnonymousCallerIsUnauthenticated`

#### Scenario: An admin reads any seller
- **WHEN** a principal with permission `insight.view` calls `GetSellerFunnel` for `seller_id=s9`
- **THEN** the response is the funnel for `s9`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAdminReadsAnySeller`

#### Scenario: A service principal without admin is denied
- **WHEN** a service principal with scope `analytics.read` calls `GetSellerFunnel` for `seller_id=s1`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestServicePrincipalWithoutAdminIsDenied`

#### Scenario: An admin RPC requires the exact admin scope
- **WHEN** a user principal with scope `insight.view:read` calls `GetPlatformOrderSummary`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAdminRPCsRequireExactAdminScope`

#### Scenario: A repository error does not leak driver text
- **WHEN** the repository returns an error whose text contains `duckdb: IO Error /data/analytics.duckdb`
- **THEN** the caller gets `Internal` with the message `internal error`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestRepositoryErrorDoesNotLeak`

#### Scenario: A cancelled caller gets Canceled
- **WHEN** the request context is cancelled while the repository call is running
- **THEN** the call returns `Canceled`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestCancelledContextMapsToCanceled`

#### Scenario: An unsupported capability is unavailable
- **WHEN** an admin calls `GetChannelFunnel` and the repository returns `query.ErrUnsupported`
- **THEN** the call returns `Unavailable` with the message `not available on this warehouse`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestUnsupportedCapabilityIsUnavailable`

#### Scenario: An invalid window is rejected before the repository
- **WHEN** an admin calls `GetTrackingQualityReport` with `window_hours=0`
- **THEN** the call returns `InvalidArgument` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestInvalidWindowIsRejectedBeforeRepository`

### Requirement: The tracking and order consumer commits only after a durable write and dead-letters a poison batch within the retry budget

The tracking and order consumer SHALL be a `consume.BatchConsumer` on `KAFKA_ANALYTICS_TOPIC` and `KAFKA_ORDER_TOPIC` in group `KAFKA_CONSUMER_GROUP`, SHALL fetch at most `BATCH_MAX_SIZE` records and wait at most `BATCH_FLUSH_INTERVAL_SECONDS` per fetch, SHALL write the tracking rows and order-fact rows of a fetch and return success only when both writes succeed so the SDK commits, SHALL return a write error unchanged so the SDK retries the same batch for a retry budget of 25 s counted from its first failure (`RetryBudget` 25 s, no `MaxAttempts`) and then dead-letters it to `KAFKA_DLQ_TOPIC` and commits, SHALL skip an envelope that is neither a tracking event nor an order event, and SHALL send an undecodable record to `KAFKA_DLQ_TOPIC` after the other records of its batch are written, without dead-lettering those. The dead-letter copy SHALL go through the redacting producer and carry the SDK `dlq-*` headers, and no header or log line SHALL contain the record key. Decode failures SHALL be counted once per handled batch, after its writes succeeded. When the dead-letter write fails, no offset of the batch SHALL be committed, and handling the batch again SHALL add no duplicate row.

#### Scenario: A poison batch is dead-lettered within the retry budget and the group moves on
- **WHEN** a batch of 2 tracking records is produced to `analytics.events` on a Redpanda broker and the warehouse writer fails every write
- **THEN** both records appear on `analytics.events.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonBatchIsDeadLetteredWithinTheRetryBudget`

#### Scenario: A decoded batch is written and acknowledged
- **WHEN** the batch handler receives 3 tracking records and 2 order-fact records and the writer succeeds
- **THEN** the writer holds 3 tracking rows and the order-fact rows of the 2 records and the handler returns nil
- **VERIFIED BY**: `analytics` `internal/events` `TestBatchHandlerWritesTrackingAndOrderFactsThenAcknowledges`

#### Scenario: A write failure is returned for retry, not skipped
- **WHEN** the batch handler receives 2 tracking records and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: `analytics` `internal/events` `TestWriteFailureIsReturnedForRetry`

#### Scenario: A non-tracking envelope is skipped without a row
- **WHEN** the batch handler receives an envelope whose type is neither `platform.analytics.v1.TrackingEvent` nor an order event type
- **THEN** the writer holds 0 rows and the handler returns nil
- **VERIFIED BY**: `analytics` `internal/events` `TestNonTrackingEnvelopeIsSkipped`

#### Scenario: An undecodable tracking payload is counted and the rest of the batch is written
- **WHEN** a batch holds one record of type `platform.analytics.v1.TrackingEvent` with a corrupt payload and 2 valid tracking records
- **THEN** the writer holds 2 rows, the decode-failure counter increases by 1 and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestUndecodableRecordIsCountedAndTheRestIsWritten`

#### Scenario: A failing decode counter does not block the batch
- **WHEN** a batch holds one corrupt tracking record and 2 valid tracking records and `RecordDecodeFailures` returns an error
- **THEN** the error is logged, the writer holds 2 rows and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestDecodeCounterFailureDoesNotFailTheBatch`

#### Scenario: A record with an empty key does not fail the batch
- **WHEN** the batch handler receives a corrupt record whose key is empty
- **THEN** the handler names that record for the dead-letter topic and the log line carries the `key_fp` of the empty key
- **VERIFIED BY**: `analytics` `internal/events` `TestEmptyKeyRecordIsHandled`

#### Scenario: A maximum-size batch is handled well inside the rebalance timeout
- **WHEN** a batch of `BATCH_MAX_SIZE` (500) tracking records is written to a DuckDB file in a temporary directory
- **THEN** one write completes in under 5 s and the options carry `MaxPollRecords` 500 and a `RetryBudget` of 25 s, so one poll takes at most the first write (5 s), the 25 s budget counted from the first failure and the last write (5 s), 35 s in all, under the 60 s group rebalance timeout
- **VERIFIED BY**: `analytics` `internal/events` `TestMaxSizeBatchWriteFitsRebalanceBudget`

#### Scenario: The batch bounds come from the settings
- **WHEN** the consumer options are built from `BATCH_MAX_SIZE=500` and `BATCH_FLUSH_INTERVAL_SECONDS=2`
- **THEN** `MaxPollRecords` is 500, `RetryBudget` is 25 s with no `MaxAttempts`, the fetch max wait is 2 s and the dead-letter topic is `analytics.events.dlq`
- **VERIFIED BY**: `analytics` `internal/events` `TestMainConsumerOptionsFromSettings`

#### Scenario: One bad record among 100 does not cost the other 99
- **WHEN** a batch of 99 valid tracking records and 1 undecodable record is handled twice on a DuckDB warehouse
- **THEN** the table holds 99 rows and each run names only the undecodable record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestOneBadRecordAmong100IsNamedAndTheRestIsWrittenOnce`

#### Scenario: A failed write counts no decode failure
- **WHEN** a batch holds an undecodable record and the warehouse write of the others fails
- **THEN** the handler returns the write error for retry, names no record for the dead-letter topic and does not change the decode-failure counter
- **VERIFIED BY**: `analytics` `internal/events` `TestWriteFailureComesBeforeDecodeFailures`

#### Scenario: Undecodable records of both topics land on their dead-letter topics
- **WHEN** a record that is not an `EventEnvelope` and then a valid record are produced to `analytics.events` and to `listing.events` on a Redpanda broker
- **THEN** each bad record appears on `analytics.events.dlq` or `listing.events.analytics.dlq` with its key, value and `dlq-*` headers within 30 s, no `dlq-*` header contains the key, and both valid records are stored
- **VERIFIED BY**: `analytics` `internal/app` `TestUndecodableRecordsAreDeadLetteredAndLaterOnesStored`

### Requirement: analytics uses the shared make and lint files and runs from the root stack

The root `Makefile` SHALL run the gate of the service with `UNIT=contexts/analytics/analytics`, use `consumer` as its default binary and lint with `packages/go/.golangci.yml`. The service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The service SHALL NOT have a compose file of its own; it runs from the root stack.

#### Scenario: The Makefile references the shared files
- **WHEN** the files of `analytics` are listed and the root `Makefile` is read
- **THEN** the service holds no `Makefile`, the root one sets `BIN_analytics := consumer`, and `cmd/` has `consumer`, `ga4-relay`, `ga4import` and `listing-replay`, otherwise the test fails and names what is missing
- **VERIFIED BY**: `analytics` `internal/app` `TestMakefileReferencesSharedFiles`

### Requirement: analytics is a unit of the root module with its own image

`contexts/analytics/analytics` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template or `third_party` directory of its own (`go-root-module`). It SHALL keep its own `Dockerfile`, built from the repository root, because DuckDB needs CGO; the image SHALL hold every binary under `cmd/`, run as a non-root user and start `/consumer`.

#### Scenario: A vendored SDK copy is refused
- **WHEN** the `analytics` tree is inspected for `third_party/`, a service-local `.golangci.yml` and a copy of `go-service.mk`
- **THEN** none exists
- **VERIFIED BY**: `analytics` `internal/app` `TestNoVendoredSDKOrLocalLintCopy`

#### Scenario: The image builds from the root with its own recipe
- **WHEN** the compose file, `make -n docker UNIT=contexts/analytics/analytics` and the Dockerfile with its ignore file are read
- **THEN** both services of the image and `make` use `contexts/analytics/analytics/Dockerfile` with the repository root as context, the last stage is non-root and the context is an allow-list
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_unit_with_cgo_is_built_by_its_own_dockerfile_from_the_root`, `test_a_go_image_runs_as_non_root_on_an_allow_list_context`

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

### Requirement: The listing and engagement consumers use the SDK and skip types they do not need

The listing consumer SHALL be a `consume.BatchConsumer` on `KAFKA_LISTING_TOPIC` in group `KAFKA_LISTING_CONSUMER_GROUP` starting at the earliest offset with dead-letter topic `KAFKA_LISTING_DLQ_TOPIC` and a `RetryBudget` of 25 s without `MaxAttempts`, and SHALL send an undecodable record to that topic, through the redacting producer, after the other records of its batch are upserted, without dead-lettering those. The one-off `listing-replay` job SHALL log and skip an undecodable record, because the live consumer has sent it to the dead-letter topic. The engagement consumer SHALL be a `consume.Consumer` on `ENGAGEMENT_EVENTS_TOPIC` in group `ENGAGEMENT_CONSUMER_GROUP` whose handler SHALL return `consume.Permanent` for an undecodable envelope or payload, so the SDK writes it to `ENGAGEMENT_DLQ_TOPIC` and commits, SHALL acknowledge a well-formed envelope whose type has no engagement fact without writing a row or a dead-letter record, and SHALL write every other decodable record to `engagement_facts`, with `MaxPollRecords` set to 1 and a `RetryBudget` of 25 s without `MaxAttempts`, so that `MaxPollRecords x (RetryBudget + 2 x one write of at most 5 s)` is 35 s, under the 60 s group rebalance timeout. The identity-events erasure consumer (`ERASURE_CONSUMER_GROUP`) SHALL use the same `MaxPollRecords` and `RetryBudget`.

#### Scenario: The listing consumer starts at the earliest offset in its own group
- **WHEN** the listing consumer spec is built from the default settings
- **THEN** it has group `analytics.listing-attrs`, topic `listing.events`, start-at-earliest true and dead-letter topic `listing.events.analytics.dlq`
- **VERIFIED BY**: `analytics` `internal/events` `TestListingConsumerSpecFromSettings`

#### Scenario: A poison listing batch is dead-lettered and the group moves on
- **WHEN** a batch of 2 `ListingChanged` records is produced to `listing.events` on a Redpanda broker and the listing writer fails every upsert
- **THEN** both records appear on `listing.events.analytics.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonListingBatchIsDeadLettered`

#### Scenario: An undecodable listing record is skipped and the batch is upserted
- **WHEN** a listing batch holds 1 corrupt record and 2 valid `ListingChanged` records
- **THEN** the writer upserts 2 listing rows and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestListingBatchSkipsUndecodableRecord`

#### Scenario: Engagement polls fit the rebalance timeout
- **WHEN** the engagement consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1 and `RetryBudget` is 25 s with no `MaxAttempts`, `1 x (25 s + 2 x 5 s)` is 35 s, under 60 s, and the erasure consumer options carry the same values
- **VERIFIED BY**: `analytics` `internal/events` `TestEngagementOptionsFitRebalanceBudget`

#### Scenario: A malformed engagement record is permanent
- **WHEN** the engagement handler receives a record whose value is not an `EventEnvelope`
- **THEN** it returns an error that wraps `events.ErrDeadLetter` (returned through `consume.Permanent`) and writes no row
- **VERIFIED BY**: `analytics` `internal/events` `TestMalformedEngagementRecordIsPermanent`

#### Scenario: An engagement type without a fact is skipped
- **WHEN** the engagement handler receives a well-formed envelope of type `ListingRatingChanged`, `DisputeResolved` or one it does not know
- **THEN** it returns nil, writes no row and logs no dead-letter warning
- **VERIFIED BY**: `analytics` `internal/events` `TestUnneededEngagementTypeIsSkipped`

#### Scenario: A valid engagement record reaches engagement_facts
- **WHEN** the engagement handler receives a `FavoriteAdded` envelope
- **THEN** the writer holds one `favorite_added` fact for that user and listing
- **VERIFIED BY**: `analytics` `internal/events` `TestValidEngagementRecordIsWritten`

#### Scenario: A failing engagement write is returned for retry
- **WHEN** the engagement handler receives a valid record and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: `analytics` `internal/events` `TestEngagementWriteFailureIsTransient`

#### Scenario: A malformed engagement record lands on the dead-letter topic and the group moves on
- **WHEN** a record that is not an `EventEnvelope` and then a valid `FavoriteAdded` record are produced to `engagement.events` on a Redpanda broker and the engagement consumer runs
- **THEN** a record with the same key and the headers `dlq-source-topic` and `dlq-error` appears on `engagement.events.analytics.dlq` within 30 s and the favourite reaches `engagement_facts`
- **VERIFIED BY**: `analytics` `internal/app` `TestMalformedEngagementRecordIsDeadLetteredAndGroupMovesOn`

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

### Requirement: A batch append looks its event ids up once
`Write` and `WriteOrderFacts` SHALL read the stored event ids of a batch with one query and SHALL insert, in the same transaction, one row for each `event_id` that is neither stored nor repeated earlier in the batch. A batch SHALL be stored completely or not at all, and the skipped tracking duplicates SHALL be counted in `duplicates_skipped`.

#### Scenario: A batch on a large table stays inside the write bound
- **WHEN** a batch of 500 new tracking records and a batch of 500 new order facts are written to tables of 1,000,000 rows
- **THEN** each write completes in under 5 s and adds 500 rows
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchOnALargeTableStaysInsideTheWriteBound`

#### Scenario: The first of two rows with one event id is stored
- **WHEN** a batch holds event `e1` twice with different listings, and `e0`, which is already stored
- **THEN** the table holds the stored `e0` unchanged and the first `e1`, and for tracking `duplicates_skipped` increases by 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchKeepsTheFirstRowOfAnEventID`

#### Scenario: A failure in the middle of a batch stores nothing
- **WHEN** the second row of a batch cannot be inserted
- **THEN** the write returns an error, the table and the duplicate counter are unchanged, and the same batch is stored once the cause is gone
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchFailureInTheMiddleStoresNothing`

#### Scenario: A late event of an erased user is stored once under the pseudonym
- **WHEN** a batch holds a late tracking event of an erased user twice, and is delivered again
- **THEN** the table holds one row for it, with the pseudonym in place of the user, session and anonymous ids and no properties or GA client id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchStoresALateEventOfAnErasedUserOnceUnderThePseudonym`
