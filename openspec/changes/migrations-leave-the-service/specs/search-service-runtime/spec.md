## ADDED Requirements

### Requirement: The query server never migrates at boot

`app.Run` SHALL NOT apply migrations. Neither the server nor the indexer SHALL have a `migrate` subcommand.

#### Scenario: The server does not migrate at boot
- **GIVEN** an empty Postgres database and a reachable OpenSearch stub
- **WHEN** `app.Run` starts
- **THEN** the table `saved_searches` does not exist after boot
- **VERIFIED BY**: `contexts/catalog/search/internal/app` `TestRunDoesNotMigrate`

## REMOVED Requirements

### Requirement: The server binary migrates through a migrate up subcommand and never at boot

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "The query server never migrates at boot" keeps what is still true; the runner and the roles are in `go-root-module`.
