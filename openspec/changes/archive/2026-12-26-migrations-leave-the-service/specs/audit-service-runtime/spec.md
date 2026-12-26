## ADDED Requirements

### Requirement: audit never migrates at boot

`app.Run` SHALL NOT apply migrations or change the schema. The initial migration in `contexts/audit/migrations/audit` SHALL be reversible.

#### Scenario: Run does not migrate
- **WHEN** `Run` starts against an empty Postgres database
- **THEN** no table of the service exists and `schema_migrations` is empty after boot
- **VERIFIED BY**: `audit` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: The initial migration creates and drops the action index
- **WHEN** migration `0001_init` is applied up and then down on an empty database
- **THEN** the index exists after up and is absent after down
- **VERIFIED BY**: `audit` `internal/store` `TestInitialMigrationActionIndex`

## REMOVED Requirements

### Requirement: Migrations are embedded and applied only by the migrate up subcommand

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "audit never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.

### Requirement: audit migrate up needs no server settings

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "The migration runner applies one folder" in `go-root-module`.
