## ADDED Requirements

### Requirement: chat never migrates at boot

`app.Run` SHALL NOT run any DDL; a service started against an unmigrated database SHALL make `SendMessage` fail with `Internal` and SHALL NOT create any table.

#### Scenario: Service boot never migrates
- **WHEN** `app.Run` starts against an empty database with no tables
- **THEN** no table is created (`chat_outbox_events` does not exist and `schema_migrations` is empty after boot) and a `SendMessage` returns `Internal` with the text `internal error`
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestBootDoesNotMigrate` (Postgres)

## MODIFIED Requirements

### Requirement: The outbox table has the SDK v1 schema

The initial migration `0001_init` SHALL create `chat_outbox_events` in the shape of `outbox.SchemaSQL` (columns `topic`, `traceparent`, `seq`; `seq` NOT NULL with a sequence default; indexes `chat_outbox_events_status_idx`, `chat_outbox_events_agg_idx`, `chat_outbox_events_pending_idx`; no v0 claim index), and SHALL have a down file that removes the whole schema of the service. Every later migration SHALL have a down file that restores the schema before it. Published rows older than 7 days SHALL be purged on a schedule.

#### Scenario: The outbox table matches the SDK schema
- **WHEN** all migrations are applied to an empty database
- **THEN** every column and index named in `outbox.SchemaSQL("chat_outbox_events")` exists, `seq` is NOT NULL and the v0 claim index does not exist
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestOutboxSchemaMatchesSDK` (Postgres)

#### Scenario: Every up migration has a down migration
- **WHEN** the migration files of `contexts/messaging/migrations/chat` are listed
- **THEN** they are `0001_init` and `0002_drop_quick_replies`, each with an up and a down file; after all are applied the down file of 0002 restores `quick_replies` with its index, and the down file of 0001 then leaves no table, index or sequence of the service
- **VERIFIED BY**: `contexts/messaging/chat/internal/store` `TestEveryUpHasDown` (Postgres)

#### Scenario: Published rows older than 7 days are purged on a schedule
- **WHEN** the service runs with the purge interval set to 100 ms in the test, and the table holds a published row aged 8 days, a published row aged 6 days and a pending row aged 8 days
- **THEN** within 2 s the 8-day published row is deleted by `outbox.Store.Purge(ctx, 7*24h)`, and the 6-day published row and the pending row remain
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPublishedRowsOlderThanSevenDaysArePurged` (Postgres)

#### Scenario: A purge failure does not stop the service
- **WHEN** the purge call returns an error while a message is sent
- **THEN** the error is logged without message content, the send succeeds and the next scheduled purge runs
- **VERIFIED BY**: `contexts/messaging/chat/internal/app` `TestPurgeFailureDoesNotStopService`

This requirement refines `buyer-notifications` "Chat message events are written through an outbox": creation order within a claimed batch stays true and is strengthened to per-thread `seq` order across batches and retries; the other clauses are unchanged, so no MODIFIED delta is needed.

### Requirement: chat is a unit of the root module and shares its make and lint files

`contexts/messaging/chat` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/messaging/chat` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run`.

#### Scenario: Make and lint files are referenced, not copied
- **WHEN** the files of `chat` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk`, `third_party` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestSharedMakeAndLintAreReferenced`

#### Scenario: main stays a thin entry point
- **WHEN** `cmd/server/main.go` is read
- **THEN** it imports `internal/app` and `internal/config`, calls `app.Run`, and defines no other function than `main` and `run`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestMainOnlyCallsAppRun`

## REMOVED Requirements

### Requirement: The service binary applies migrations through a migrate up subcommand and never at boot

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "chat never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.
