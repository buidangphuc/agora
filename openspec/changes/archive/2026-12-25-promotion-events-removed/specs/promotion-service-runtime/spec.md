## MODIFIED Requirements

### Requirement: Settings load through the SDK and refuse unsafe configuration

`promotion` SHALL load its settings with `config.Load` from go-sdk. `ENV`, `GRPC_PORT`, `DATABASE_URL`, `UPSTREAM_LISTING_ADDR` and `UPSTREAM_AUDIT_ADDR` SHALL be required with no default in every `ENV`; an upstream the service calls has no mode where its address may be empty. The service SHALL read no environment variable that switches a dependency on or off; the only allowed flags are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`. `GRPC_REFLECTION_ENABLED` SHALL default to false and SHALL be refused unless `ENV` is `local` or `test`. IF `ENV` is staging or prod, THEN `KAFKA_BROKERS` SHALL be required. `MAX_AD_BID` and `MAX_AD_BUDGET` SHALL be greater than zero. `UPSTREAM_CALL_TIMEOUT_SECONDS` SHALL NOT exist: upstream calls use the SDK 2 s bound. Durations (`SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY`, `FEATURE_FLAGS_EVAL_TIMEOUT`) SHALL be Go durations. The subcommand `migrate up` SHALL need only `ENV` and `DATABASE_URL`. `.env.example` SHALL list every declared key.

#### Scenario: Missing ENV is refused
- **WHEN** settings load with `GRPC_PORT`, `DATABASE_URL` and `UPSTREAM_LISTING_ADDR` set and `ENV` unset
- **THEN** `Load` returns an error that names `ENV` and no settings are returned
- **VERIFIED BY**: `promotion` `internal/config` `TestLoadRequiresEnv`

#### Scenario: Missing database URL or upstream address is refused
- **WHEN** settings load under `ENV=local`, once without `DATABASE_URL`, once without `UPSTREAM_LISTING_ADDR` and once without `UPSTREAM_AUDIT_ADDR`
- **THEN** each load returns an error naming the missing key
- **VERIFIED BY**: `promotion` `internal/config` `TestLoadRequiresDatabaseURLAndUpstreamAddrs`

#### Scenario: Retired enable flags are not read
- **WHEN** `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `FEATURE_FLAGS_ENABLED=false` and `OUTBOX_ENABLED=false` are set and `DATABASE_URL` is unset
- **THEN** `Load` still returns the missing `DATABASE_URL` error, and no `Settings` field carries an `env` tag ending in `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `promotion` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: Reflection is off by default and refused outside local
- **WHEN** settings load under `ENV=local` with no reflection variable, and again under `ENV=prod` with `GRPC_REFLECTION_ENABLED=true`
- **THEN** the first load has `ReflectionEnabled` false and the second returns an error naming `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `promotion` `internal/config` `TestReflectionDefaultOffAndRefusedInStrictEnv`

#### Scenario: Strict ENV requires brokers
- **WHEN** settings load under `ENV=staging` without `KAFKA_BROKERS`
- **THEN** the load returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `promotion` `internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: Ad limits must be positive
- **WHEN** `MAX_AD_BID` or `MAX_AD_BUDGET` is `0`, `-5` or `abc`, and then `1`
- **THEN** the first three values are rejected and `1` is accepted for each key
- **VERIFIED BY**: `promotion` `internal/config` `TestAdCapsDefaultsAndValidation`

#### Scenario: The retired call timeout key is not read
- **WHEN** `UPSTREAM_CALL_TIMEOUT_SECONDS=0.01` is set and `DATABASE_URL` is unset
- **THEN** `Load` returns the missing `DATABASE_URL` error and no `Settings` field carries the key
- **VERIFIED BY**: `promotion` `internal/config` `TestRetiredCallTimeoutKeyNotRead`

#### Scenario: Migrate settings need only ENV and the database URL
- **WHEN** the migrate settings load with only `ENV=local` and `DATABASE_URL` set, and again with `DATABASE_URL` unset
- **THEN** the first load succeeds and the second returns an error naming `DATABASE_URL`
- **VERIFIED BY**: `promotion` `internal/config` `TestLoadMigrateNeedsOnlyEnvAndDatabaseURL`

#### Scenario: .env.example matches the settings
- **WHEN** the drift check runs over `Settings` and `.env.example`
- **THEN** every declared key is present once in the file and every key in the file is declared
- **VERIFIED BY**: `promotion` `internal/config` `TestEnvExampleInSync`

## REMOVED Requirements

### Requirement: Boot fails fast without a database and migrations run only through migrate up

**Reason**: its scenario about the outbox schema goes with the table.
**Migration**: "Boot fails fast without a database and migrations run only through migrate up, without an outbox" keeps every other scenario.

### Requirement: Voucher and campaign changes are published through a transactional outbox

**Reason**: no service consumes `promotion.events`, and the events were incomplete: updates, deactivations and redemptions sent none.
**Migration**: a service that needs a voucher or a campaign reads it through `VoucherService` or `FlashSaleService`.

## ADDED Requirements

### Requirement: Boot fails fast without a database and migrations run only through migrate up, without an outbox

`app.Run` SHALL open Postgres with `postgres.Open` and SHALL return an error, opening no listener, when the database is unreachable. `app.Run` SHALL NOT apply migrations. The service binary SHALL provide the subcommand `server migrate up`, which SHALL apply the embedded migrations with the SDK `migrate.Up` and exit; it SHALL be idempotent, and a migration error, including a dirty version, SHALL make it return an error and exit non-zero. Any other subcommand SHALL be refused and start nothing. The production binary SHALL contain no in-memory repository: the fakes in `internal/store/storefake` SHALL be imported only by test files.

#### Scenario: Unreachable database fails boot
- **WHEN** `app.Run` starts with a `DATABASE_URL` that points to a closed port
- **THEN** it returns an error within 8 s and the gRPC port is not listening
- **VERIFIED BY**: `promotion` `internal/app` `TestRunFailsOnUnreachableDatabase`

#### Scenario: Boot does not migrate
- **WHEN** `app.Run` starts against a reachable empty database
- **THEN** no table `vouchers` and no table `schema_migrations` exists after boot
- **VERIFIED BY**: `promotion` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: migrate up applies migrations to an empty database
- **WHEN** `migrate up` runs against an empty database
- **THEN** the tables `vouchers`, `voucher_reservations`, `flash_sale_campaigns` and `flash_sale_holds` exist and `schema_migrations` is at the last embedded version and not dirty
- **VERIFIED BY**: `promotion` `internal/app` `TestMigrateUpMigratesEmptyDatabase`

#### Scenario: migrate up twice is a no-op
- **WHEN** `migrate up` runs twice in a row against an empty database
- **THEN** both runs return no error and the version stays the same
- **VERIFIED BY**: `promotion` `internal/app` `TestMigrateUpTwiceIsNoop`

#### Scenario: A dirty migration state fails migrate up
- **WHEN** `migrate up` runs against a database whose `schema_migrations` row is dirty
- **THEN** it returns an error and the version row is unchanged
- **VERIFIED BY**: `promotion` `internal/app` `TestMigrateUpFailsOnDirtyState`

#### Scenario: An unknown subcommand is refused
- **WHEN** the binary entry runs with the arguments `migrate down` and with `serve`
- **THEN** each returns an error naming the subcommand, no listener opens and no migration runs
- **VERIFIED BY**: `promotion` `internal/app` `TestExecuteRejectsUnknownSubcommand`

#### Scenario: Production code has no in-memory backend
- **WHEN** `go list -deps ./cmd/server` runs
- **THEN** the output does not contain `internal/store/storefake`
- **VERIFIED BY**: `promotion` `internal/store` `TestFakesNotImportedByProductionCode`

### Requirement: Voucher and campaign writes publish no event

`promotion` SHALL own no outbox table and SHALL produce no domain event. `CreateVoucher` and `CreateCampaign` SHALL not depend on Kafka. The service
SHALL use a Kafka producer only for the dead-letter topics of its consumers. A call without a request id SHALL get one, and its log lines SHALL carry it.

#### Scenario: Creating a voucher or a campaign publishes nothing
- **WHEN** a voucher and a campaign are created in a migrated database
- **THEN** both are stored and the database has no table `promotion_outbox`
- **VERIFIED BY**: `promotion` `internal/store` `TestCreatesWorkWithoutTheOutboxTable`

#### Scenario: A Kafka outage does not fail the write
- **WHEN** the brokers are unreachable and a seller creates a voucher
- **THEN** the call returns OK with the id of the voucher
- **VERIFIED BY**: `promotion` `internal/app` `TestKafkaOutageDoesNotFailAWrite`

#### Scenario: A refused caller stores no voucher
- **WHEN** a seller without the `admin` scope calls `CreateVoucher` with scope PLATFORM
- **THEN** the call returns `PermissionDenied` and no voucher is stored
- **VERIFIED BY**: `promotion` `internal/rpc` `TestRefusedCallerStoresNoVoucher`

#### Scenario: A call without a request id still gets one
- **WHEN** an admin calls `CreateVoucher` with no `x-request-id` metadata, and again with `req-9`
- **THEN** every log line of the first call has the same generated id, and the log line of the second has `req-9`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestCallWithoutRequestIDGetsOneInTheLog`
