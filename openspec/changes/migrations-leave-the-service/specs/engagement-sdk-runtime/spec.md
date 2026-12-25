## ADDED Requirements

### Requirement: engagement never migrates at boot

`app.Run` SHALL NOT apply any migration. The SQL is in `contexts/community/migrations/engagement`.

#### Scenario: Engagement SDK: The service never migrates at boot
- **WHEN** `app.Run` starts against a database on which no migration was applied
- **THEN** no table of the service and no `schema_migrations` row exists after `app.Run` returned
- **VERIFIED BY**: `engagement` `internal/app` `TestRunDoesNotMigrate`

## MODIFIED Requirements

### Requirement: The initial migration creates the SDK outbox

The initial migration `0001_init` SHALL create `engagement_outbox_events` with the SDK schema (`outbox.SchemaSQL`) next to the unused legacy `outbox` table. The down migrations, run in reverse order, SHALL remove the whole schema of the service.

#### Scenario: Engagement SDK: Down migration removes the schema
- **WHEN** every migration is applied and then reverted in reverse order
- **THEN** no table, index or sequence of the service remains
- **VERIFIED BY**: `engagement` `internal/store` `TestInitialMigrationFilesAndDown`

#### Scenario: Engagement SDK: Service role keeps its grants
- **WHEN** `0001_init` is applied by the migration owner role
- **THEN** the service role can insert into and select from `engagement_outbox_events` and the legacy `outbox` table
- **VERIFIED BY**: `engagement` `internal/store` `TestMigrationFolder`

### Requirement: engagement follows the ADR-0016 layout and keeps no runtime fallback

`contexts/community/engagement` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/community/engagement` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run`. The packages `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository` and `consumer` SHALL NOT exist. Non-test Go files SHALL NOT contain `InMemory`, `Noop` or `RequireDurableStorage`, no non-test file SHALL import the fake-store package `internal/store/storetest`, and the service SHALL NOT read an environment variable that switches Postgres, Kafka, the outbox, a consumer or the sweep on or off.

#### Scenario: Engagement SDK: Old packages are gone
- **WHEN** the packages under `internal/` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository`, `consumer` is present and `app`, `config`, `rpc`, `engagement`, `store`, `events`, `upstream` are
- **VERIFIED BY**: `engagement` `internal/docs` `TestLayoutFollowsADR0016`

#### Scenario: Engagement SDK: No fallback code in the binary
- **WHEN** every non-test `.go` file under `cmd` and `internal` is scanned
- **THEN** none contains `InMemory`, `Noop`, `RequireDurableStorage`, `DATABASE_ENABLED`, `KAFKA_ENABLED` or `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and none outside `internal/store/storetest` imports `internal/store/storetest`
- **VERIFIED BY**: `engagement` `internal/docs` `TestNoRuntimeFallbacks`

#### Scenario: Engagement SDK: A reintroduced enable flag fails the scan
- **WHEN** the scan runs over a fixture tree whose non-test file declares `KAFKA_ENABLED` or constructs `NewInMemoryRepository`
- **THEN** the scan reports a violation for that file and the layout gate fails
- **VERIFIED BY**: `engagement` `internal/docs` `TestNoRuntimeFallbacksDetectsViolation`

#### Scenario: Engagement SDK: Makefile uses the shared files
- **WHEN** the files of `engagement` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `engagement` `internal/docs` `TestMakefileUsesSharedFiles`

## REMOVED Requirements

### Requirement: Migrations are applied by a subcommand and never at boot

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "engagement never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.
