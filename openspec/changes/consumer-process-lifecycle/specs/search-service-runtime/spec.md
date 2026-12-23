## ADDED Requirements

### Requirement: search loads its settings through the SDK, and both binaries need a port and a database

`search` SHALL load the settings of the query server (`config.Load`) and of the indexer (`config.LoadIndexer`) with the SDK `config.Load`. `ENV` SHALL be required and `GRPC_PORT` SHALL be required for both; the indexer serves only the health service on it. Neither settings struct SHALL declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `SHUTDOWN_GRACE_SECONDS` or any key ending in `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`. `GRPC_REFLECTION_ENABLED` SHALL default to false and `Load` SHALL refuse true unless `ENV` is `local` or `test`, before any group is validated. Both SHALL require `DATABASE_URL` in every `ENV`. `OPENSEARCH_URL` SHALL be required by both settings structs. The indexer SHALL refuse a `SHUTDOWN_GRACE` (Go duration, default `10s`) that is not positive. The OpenTelemetry service name SHALL default to `search` for the server and `search-indexer` for the indexer when `OTEL_SERVICE_NAME` is unset. `.env.example` at the service root SHALL list exactly the keys the two settings structs declare.

#### Scenario: An unset ENV refuses to load

- **WHEN** `config.Load` and `config.LoadIndexer` run with every variable set except `ENV`
- **THEN** each returns an error that names `ENV`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestLoadRequiresEnv`

#### Scenario: A missing gRPC port refuses to load the server

- **WHEN** `config.Load` runs with `ENV=local` and `DATABASE_URL` set but no `GRPC_PORT`
- **THEN** it returns an error that names `GRPC_PORT`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestServerLoadRequiresGRPCPort`

#### Scenario: Retired enable flags are not declared

- **WHEN** the env keys declared by the server and indexer settings structs are listed
- **THEN** the list holds none of `DATABASE_ENABLED`, `KAFKA_ENABLED` and `SHUTDOWN_GRACE_SECONDS`, and no key ending in `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestNoDependencyEnableFlags`

#### Scenario: .env.example matches the settings

- **WHEN** `.env.example` is compared with the keys of both settings structs
- **THEN** no declared key is missing from the file and no key in the file is undeclared
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestEnvExampleInSync`

#### Scenario: Reflection is off by default

- **WHEN** `config.Load` runs with `ENV=local` and no `GRPC_REFLECTION_ENABLED`
- **THEN** `ReflectionEnabled` is false
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestReflectionDefaultsOff`

#### Scenario: Reflection is refused in a strict environment

- **WHEN** `config.Load` runs with `ENV=dev` (any value other than `local` or `test`) and `GRPC_REFLECTION_ENABLED=true`, and also with `DATABASE_URL` unset
- **THEN** the returned error names `GRPC_REFLECTION_ENABLED` and does not name `DATABASE_URL`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestLoadRefusesReflectionInStrictEnv`

#### Scenario: The server requires a database URL in every environment

- **WHEN** `config.Load` runs with `ENV=local`, `GRPC_PORT=50052` and no `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestServerLoadRequiresDatabaseURL`

#### Scenario: The indexer requires a database URL

- **WHEN** `config.LoadIndexer` runs with every required variable set except `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestIndexerLoadRequiresDatabaseURL`

#### Scenario: An empty OPENSEARCH_URL refuses to load

- **WHEN** `config.Load` and `config.LoadIndexer` each run with `ENV=local` and every other required key set but `OPENSEARCH_URL` empty
- **THEN** each returns an error that names `OPENSEARCH_URL`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestValidateRequiresOpenSearchURL`

#### Scenario: An unset SHUTDOWN_GRACE defaults to 10s for the indexer

- **WHEN** `config.LoadIndexer` runs with `ENV=local`, `UPSTREAM_AI_ADDR` and `OPENSEARCH_URL` set and no `SHUTDOWN_GRACE`, and again with `SHUTDOWN_GRACE=0s`
- **THEN** the first returns `ShutdownGrace` equal to 10 seconds and the second returns an error that names `SHUTDOWN_GRACE`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestIndexerShutdownGraceDefaultsAndValidates`

#### Scenario: The OpenTelemetry service name defaults per binary

- **WHEN** `config.Load` and `config.LoadIndexer` run with `ENV=local`, their required keys set and no `OTEL_SERVICE_NAME`
- **THEN** the server settings carry service name `search` and the indexer settings carry `search-indexer`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestOTelServiceNameDefaultsPerBinary`

#### Scenario: A missing gRPC port refuses to load the indexer
- **WHEN** `config.LoadIndexer` runs with every required variable set except `GRPC_PORT`
- **THEN** it returns an error that names `GRPC_PORT`
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestIndexerLoadRequiresGRPCPort`

### Requirement: The indexer is ready only while its consumers reach Kafka

`app.RunIndexer` SHALL serve `grpc.health.v1.Health` on `GRPC_PORT` and no other RPC. It SHALL register the `Check` of each of its consumers, so the overall status is NOT_SERVING while no broker answers or an offset commit or a dead-letter write is failing. The `liveness` service SHALL stay SERVING meanwhile, and a broker outage SHALL NOT end the process. On shutdown the indexer SHALL drain health first and then stop its consumers.

#### Scenario: A broker outage makes the indexer not ready
- **WHEN** the broker of a running indexer stops and later starts again
- **THEN** the overall status turns NOT_SERVING within 11 s and SERVING again within 60 s of the restart, `liveness` stays SERVING and `RunIndexer` does not return
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestIndexerReadinessFollowsKafka`

## REMOVED Requirements

### Requirement: search loads its settings through the SDK and declares no dependency enable flag

**Reason**: the scenario "The indexer loads without a database" no longer holds: the indexer needs `DATABASE_URL` for the erasure consumer and `GRPC_PORT` for its health service.
**Migration**: Replaced by "search loads its settings through the SDK, and both binaries need a port and a database", which keeps the other scenarios unchanged.
