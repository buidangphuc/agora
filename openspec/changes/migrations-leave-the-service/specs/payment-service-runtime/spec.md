## ADDED Requirements

### Requirement: payment never migrates at boot

`app.Run` SHALL NOT apply, create or alter any schema. The migration `0001_init` of `contexts/payment/migrations/payment` SHALL be reversible.

#### Scenario: Booting the service never migrates
- **WHEN** `app.Run` starts against an empty Postgres with no migration applied
- **THEN** no table of the service is created and the overall health status is NOT_SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Payout queue: The queue index is applied and reverted
- **WHEN** `0001_init` is applied up, down and up again
- **THEN** `payout_requests` has the index on `(status, created_at, id)` after each up, and no table is left after the down
- **VERIFIED BY**: `payment` `internal/store` `TestMigrationsApplyUpDownUp`

## REMOVED Requirements

### Requirement: Migrations run only through the migrate subcommand

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "payment never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.
