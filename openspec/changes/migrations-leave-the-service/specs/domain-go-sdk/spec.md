## ADDED Requirements

### Requirement: listing never migrates at boot and its outbox table has the SDK v1 shape

`app.Run` SHALL NOT run, create or alter any migration or table at boot, in any `ENV`. Migration `0001_init` SHALL create `outbox_events` in the shape of `outbox.SchemaSQL("outbox_events")`, and `0002_newest_first_index` SHALL add the index of the newest-first list. Each migration SHALL have a down file, and the down files run in reverse order SHALL remove the whole schema of the service. Rows that are `pending` SHALL be published by the SDK relayer in `seq` order per listing id.

#### Scenario: Domain SDK: Migrations build the v1 outbox on an empty database
- **WHEN** the migrations run on an empty database
- **THEN** `outbox_events` has the columns `topic`, `traceparent` and `seq` (NOT NULL, default from the sequence) and the indexes `outbox_events_agg_idx` and `outbox_events_pending_idx`, and `schema_migrations` is at 4
- **VERIFIED BY**: `listing` `internal/store` `TestMigrationsBuildV1Outbox`

#### Scenario: Domain SDK: Pending rows are relayed in seq order
- **WHEN** 5 rows of 2 listings are `pending` and the service starts
- **THEN** all 5 are published to `listing.events` in `seq` order per listing id
- **VERIFIED BY**: `listing` `internal/app` `TestPendingRowsArePublishedInSeqOrder`

#### Scenario: Domain SDK: Boot does not migrate
- **WHEN** `app.Run` starts against an empty database and is cancelled after 3 s
- **THEN** no table of the service exists and `schema_migrations` is empty
- **VERIFIED BY**: `listing` `internal/app` `TestRunDoesNotMigrate`

## MODIFIED Requirements

### Requirement: listing is a unit of the root module with the ADR-0016 layout

`contexts/catalog/listing` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/catalog/listing` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run(ctx, settings)`. The packages `internal/bootstrap`, `internal/grpcserver`, `internal/interceptor`, `internal/observability`, `internal/handler`, `internal/service`, `internal/repository`, `internal/consumer`, `internal/upstream` and `internal/storage` SHALL NOT exist; their code SHALL live in `internal/app`, `internal/rpc`, `internal/listing`, `internal/store`, `internal/events`, `internal/screen`, `internal/audit` and `internal/objects`.

#### Scenario: Domain SDK: Makefile references the shared files
- **WHEN** the files of `listing` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `listing` `internal/app` `TestMakefileUsesSharedBuildFiles`

#### Scenario: Domain SDK: Superseded packages are gone
- **WHEN** the directories under `contexts/catalog/listing/internal` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `interceptor`, `observability`, `handler`, `service`, `repository`, `consumer`, `upstream`, `storage` exists and each of `app`, `config`, `rpc`, `listing`, `store`, `events`, `objects`, `screen`, `audit` does
- **VERIFIED BY**: `listing` `internal/app` `TestLegacyPackagesRemoved`

## REMOVED Requirements

### Requirement: The binary applies migrations and the outbox table has the SDK v1 shape

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "listing never migrates at boot and its outbox table has the SDK v1 shape" keeps what is still true; the runner and the roles are in `go-root-module`.
