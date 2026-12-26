## ADDED Requirements

### Requirement: order never migrates at boot

Starting the service SHALL NOT apply any migration: boot opens Postgres and serves, and a missing schema surfaces as an error of the first query, never as an automatic migration. The binary SHALL refuse any command other than `reconcile`.

#### Scenario: Boot never migrates
- **WHEN** `app.Run` starts against an empty Postgres on which no migration ran
- **THEN** no table of the service exists afterwards (the process may report the missing schema but creates nothing)
- **VERIFIED BY**: `order` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: An unknown subcommand is refused
- **WHEN** `server migrate up` or `server migrate down` runs
- **THEN** it exits non-zero with a usage message and touches no database
- **VERIFIED BY**: `order` `cmd/server` `TestUnknownSubcommandRefused`

## REMOVED Requirements

### Requirement: Migrations run only through the migrate subcommand

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "order never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.
