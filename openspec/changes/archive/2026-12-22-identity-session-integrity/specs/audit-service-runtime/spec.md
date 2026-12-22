## ADDED Requirements

### Requirement: Audit event ids are full UUIDs

`team-audit` SHALL generate every audit event id as `audit_` followed by a full 36-character UUID (42 characters in total), in the Postgres writer and in the in-memory test store. Ids already stored SHALL be left unchanged. A primary-key collision SHALL still return `AlreadyExists`.

#### Scenario: Generated ids carry a full UUID
- **WHEN** an audit event is written
- **THEN** its id matches `^audit_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$` and fits the `VARCHAR(64)` column
- **VERIFIED BY**: team-audit `internal/store` `TestNewEventIDIsFullUUID`

#### Scenario: Many events never collide on id
- **WHEN** 100000 ids are generated
- **THEN** all are distinct
- **VERIFIED BY**: team-audit `internal/store` `TestNewEventIDHundredThousandDistinct`

#### Scenario: A duplicate primary key still returns AlreadyExists
- **WHEN** an insert hits an existing id
- **THEN** the call fails `AlreadyExists`
- **VERIFIED BY**: team-audit `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`

#### Scenario: Previously stored short ids stay readable
- **WHEN** a row with id `audit_1a2b3c4d` exists and the audit log is queried
- **THEN** the row is returned unchanged
- **VERIFIED BY**: team-audit `internal/store` `TestLegacyShortIDRowStillListed`
