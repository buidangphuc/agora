## MODIFIED Requirements

### Requirement: Action index serves action-only queries

The `audit_events` table SHALL have the index `idx_audit_events_action_created` on `(action, created_at DESC)`, created by the initial migration and removed with the table by its down migration.

#### Scenario: Migration creates and drops the index
- **WHEN** the initial migration is applied up and then down on an empty database
- **THEN** the index exists after up and is absent after down
- **VERIFIED BY**: `audit` `internal/store` `TestInitialMigrationActionIndex`

#### Scenario: Migration up is re-runnable without failure
- **WHEN** the migrations run twice in a row
- **THEN** the second run does not fail and the version stays the same
- **VERIFIED BY**: `audit` `internal/store` `TestMigrationFolder`
