## ADDED Requirements

### Requirement: notification boots on the real database and broker or fails, and never migrates

`app.Run` SHALL open Postgres with `postgres.Open`, register the `postgres` health checker and start the server and consumers; it SHALL NOT run migrations at boot. An unreachable database SHALL make `app.Run` return an error in every `ENV`, with already opened resources closed. The service SHALL NOT start with a nil pool, SHALL NOT use an in-memory repository, deduper or state store outside tests, and SHALL return no `Unimplemented` for the alert or preferences RPCs. A consumer that stops with an error SHALL stop the process with that error.

#### Scenario: An unreachable database fails boot
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error within 10 s and the gRPC port is never listening
- **VERIFIED BY**: `notification` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: Boot never migrates
- **WHEN** `app.Run` starts against an empty Postgres (`testkit.EmptyDB`)
- **THEN** no table is created by `app.Run` and `schema_migrations` is empty
- **VERIFIED BY**: `notification` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Migrate then boot serves every RPC
- **WHEN** `app.Run` starts on a migrated database (`testkit.MigratedDB`) with a Redpanda broker from `testkit.Redpanda`
- **THEN** the tables `notifications`, `alert_subscriptions`, `notification_prefs`, `processed_events` and `listing_last_seen` exist and `SubscribeAlert`, `GetNotificationPrefs` and `ListNotifications` with a user principal return `OK`
- **VERIFIED BY**: `notification` `internal/app` `TestMigrateThenRunServesAllRPCs`

#### Scenario: A consumer failure stops the process
- **WHEN** one consumer component returns an error while the server runs
- **THEN** `app.Run` returns that error and the health service reports NOT_SERVING on the overall name
- **VERIFIED BY**: `notification` `internal/app` `TestConsumerErrorStopsRun`

#### Scenario: Postgres open is bounded and fails fast
- **WHEN** `postgres.Open` is given an address that accepts no connection (the SDK ping bound is 5 s)
- **THEN** `app.Run` returns the wrapped `ping database` error within 10 s; the 5 s bound itself is inherited from the SDK and tested there
- **VERIFIED BY**: `notification` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: Docker-backed tests never skip
- **WHEN** the suite runs with `GO_SDK_REQUIRE_DOCKER=1` and Docker is unavailable
- **THEN** the Docker-backed tests (`testkit.Postgres`, `testkit.Redpanda`) fail instead of skipping, and `make check` exits non-zero
- **VERIFIED BY**: `notification` `internal/app` `TestDockerRequiredNeverSkips`

#### Scenario: Production wiring has no in-memory fallback
- **WHEN** the non-test Go sources of `cmd/` and `internal/` are scanned
- **THEN** none contains `InMemory`, `Noop`, `mock mode`, `lookup disabled` or `RequireDurableStorage`
- **VERIFIED BY**: `notification` `internal/app` `TestNoRuntimeFallbacksInSource`

## REMOVED Requirements

### Requirement: Boot uses the real database and broker or fails

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "notification boots on the real database and broker or fails, and never migrates" keeps what is still true; the runner and the roles are in `go-root-module`.
