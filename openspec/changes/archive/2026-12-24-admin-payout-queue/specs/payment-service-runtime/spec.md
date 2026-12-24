## MODIFIED Requirements

### Requirement: Migrations run only through the migrate subcommand

The `server` binary SHALL accept the subcommand `migrate up`, which applies the embedded migrations of `contexts/payment/payment/internal/store/migrations` (`0001_init` and `0002_payout_queue`) with the SDK `migrate.Up` against `DATABASE_URL` and exits 0 on success, non-zero on failure. `app.Run` SHALL NOT apply, create or alter any schema. The compose stack SHALL run a `payment-migrate` service from the service image with `migrate up`, and the gitops chart SHALL run the same command in an Argo PreSync Job (deploy track).

#### Scenario: The migrate subcommand applies every embedded migration
- **WHEN** `server migrate up` runs against an empty Postgres
- **THEN** it exits 0 and `payment_outbox_events` has the columns `seq`, `topic` and `traceparent`, and a second run exits 0 and changes nothing
- **VERIFIED BY**: `payment` `internal/app` `TestMigrateUpAppliesEveryEmbeddedMigration`

#### Scenario: The migrate subcommand fails on an unreachable database
- **WHEN** `server migrate up` runs with a `DATABASE_URL` that refuses connections
- **THEN** it exits non-zero and its log names the database open failure
- **VERIFIED BY**: `payment` `internal/app` `TestMigrateUpFailsOnUnreachableDatabase` and `TestMigrateSubcommandRunsMigrationsAndFailsNonZero`

#### Scenario: Booting the service never migrates
- **WHEN** `app.Run` starts against an empty Postgres with no migration applied
- **THEN** no table is created and the overall health status is NOT_SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Payout queue: The queue index is applied and reverted
- **WHEN** the migrations are applied up, the down file of `0002_payout_queue` runs, then the down file of `0001_init`, then both up files
- **THEN** `payout_requests` has the index on `(status, created_at, id)` after each up and not after the down, and no table is left after the down of `0001_init`
- **VERIFIED BY**: `payment` `internal/store` `TestMigrationsApplyUpDownUp`
