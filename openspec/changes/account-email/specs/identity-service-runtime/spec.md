## ADDED Requirements

### Requirement: Expired mails and reset tokens are purged

The retention sweeper SHALL delete `account_mails` and `password_reset_tokens` rows 24 hours after their `expires_at`, in batches of `SESSION_SWEEP_BATCH_SIZE`. It SHALL log counts only.

#### Scenario: Account email: A sweep deletes old mails and reset tokens and keeps the others
- **WHEN** a sweep runs over mails and reset tokens that expired 25 hours ago, expired 23 hours ago and are still live, with more old rows than one batch
- **THEN** only the rows that expired 25 hours ago are gone
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestPurgeAccountMailsAndResetTokens`, `contexts/identity/identity/internal/identity/session_sweeper_mail_test.go` `TestSweeperPurgesMailsInBatches`

#### Scenario: Account email: A failed mail purge does not stop the sweeper
- **WHEN** the purge of the mails fails on one tick
- **THEN** the tick logs a warning with counts only, returns no error, and the next tick purges the rows
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/session_sweeper_mail_test.go` `TestSweeperSurvivesAFailedMailPurge`

## MODIFIED Requirements

### Requirement: The database is always on and migrations run only through the migrate subcommand

`app.Run` SHALL open Postgres with `postgres.Open` and SHALL return an error, in every ENV, when the database is unreachable. The service SHALL NOT apply migrations at boot. The binary SHALL provide the subcommand `server migrate up`, which applies every embedded migration of `internal/store/migrations` in order with the SDK `migrate.Up` and exits 0 on success, and SHALL return a non-zero exit when a migration fails or the migration state is dirty. Compose SHALL run `identity-migrate` from the service image with `migrate up`, and gitops SHALL run it as an Argo PreSync Job (both in change `deploy-go-sdk-v1`). The initial migration SHALL create `identity_outbox_events` in the shape of the SDK outbox schema. The server binary SHALL NOT link the in-memory fakes of `internal/store/storetest`.

#### Scenario: An unreachable database fails boot locally
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error within 10 s and nothing listens on the gRPC or JWKS port
- **VERIFIED BY**: `identity` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: The server binary does not link the in-memory fakes
- **WHEN** `go list -deps ./cmd/server` runs
- **THEN** the output contains no package path ending in `storetest`
- **VERIFIED BY**: `identity` `internal/app` `TestServerBinaryExcludesFakes`

#### Scenario: An empty database is migrated by the subcommand
- **WHEN** `app.Migrate` (the code behind `server migrate up`) runs against an empty Postgres, and then `app.Run` starts
- **THEN** `schema_migrations` reports the newest embedded version, not dirty, and `Register` followed by `Login` through gRPC succeeds
- **VERIFIED BY**: `identity` `internal/app` `TestMigrateUpAppliesAllMigrations`

#### Scenario: The service never migrates at boot
- **WHEN** `app.Run` starts against an empty Postgres that no one migrated
- **THEN** the `schema_migrations` table and the `users` table do not exist after `Run` has started and been cancelled
- **VERIFIED BY**: `identity` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: The binary dispatches migrate up
- **WHEN** `main` is run with the arguments `migrate up` against an empty Postgres, with `migrate` alone, and with `migrate down`
- **THEN** the first exits 0 and leaves a clean version, the other two exit non-zero with a usage line and change nothing, and none of the three starts a listener
- **VERIFIED BY**: `identity` `cmd/server` `TestMigrateSubcommandDispatch`

#### Scenario: A dirty migration state fails the subcommand
- **WHEN** `schema_migrations.dirty` is true and `app.Migrate` runs
- **THEN** it returns an error naming the dirty version and applies nothing
- **VERIFIED BY**: `identity` `internal/app` `TestMigrateFailsWhenStateIsDirty`

#### Scenario: A failed migration leaves no half-started server
- **WHEN** a migration fails during `app.Migrate`
- **THEN** it returns an error and nothing listens on the gRPC or JWKS port, because `Migrate` never starts a listener
- **VERIFIED BY**: `identity` `internal/app` `TestMigrateFailsWhenStateIsDirty`

#### Scenario: The outbox table has the SDK shape
- **WHEN** the initial migration has run and a second table is created with `outbox.SchemaSQL`
- **THEN** `identity_outbox_events` has the same columns, types, nullability and defaults as that table, and the same status, aggregate and pending indexes
- **VERIFIED BY**: `identity` `internal/store` `TestOutboxTableMatchesSDKSchema`

#### Scenario: The initial migration is reversible
- **WHEN** every migration runs up, then down in reverse order, then up again
- **THEN** the ten identity tables exist after each up, the nine tables of the initial migration after the down of `0002`, and none after the last down
- **VERIFIED BY**: `identity` `internal/store` `TestMigrationsApplyUpDownUp`
