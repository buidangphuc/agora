## ADDED Requirements

### Requirement: verification needs its database at boot and never migrates

`app.Run` SHALL open Postgres with `postgres.Open` in every `ENV`, including `local`, and SHALL return an error before the gRPC port opens when the database is unreachable. `app.Run` SHALL NOT apply migrations; the migration image of its context does. Readiness SHALL NOT depend on Kafka or any upstream. There SHALL be no in-memory repository on the runtime path. The Postgres store SHALL keep the semantics of the former repository: a review of a non-PENDING submission is `ErrAlreadyReviewed` and is final, an unknown id is `ErrNotFound`, and the newest submission per submitter is returned for status.

#### Scenario: An unreachable database fails boot locally
- **WHEN** `Run` starts with `ENV=local` and `DATABASE_URL` pointing at a closed port
- **THEN** `Run` returns an error within 10 s and the configured gRPC port accepts no connection
- **VERIFIED BY**: `verification` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: Submit and review round trip on a real database
- **WHEN** user "u-1" submits KYC and an admin reviews it as approve against a migrated Postgres
- **THEN** the store returns VERIFIED with `reviewed_at` set and GetLatestByUser returns the same row
- **VERIFIED BY**: `verification` `internal/store` `TestPostgresSubmitReviewRoundTrip`

#### Scenario: A decision is final in the store
- **WHEN** two reviews target the same PENDING submission, the second after the first
- **THEN** the first returns the new status and the second returns `ErrAlreadyReviewed` leaving the first decision stored
- **VERIFIED BY**: `verification` `internal/store` `TestPostgresUpdateStatusIsFinal`

#### Scenario: Unknown submission in the store
- **WHEN** the store is asked for id "kyc_missing" and for the latest of a user who never submitted
- **THEN** both return `ErrNotFound`
- **VERIFIED BY**: `verification` `internal/store` `TestPostgresNotFound`

#### Scenario: One user's status is not another's
- **WHEN** user "u-1" has a submission and the store is asked for the latest of user "u-2"
- **THEN** it returns `ErrNotFound` for "u-2" and the row of "u-1" is untouched
- **VERIFIED BY**: `verification` `internal/store` `TestPostgresStatusIsPerUser`

#### Scenario: Status is the latest submission by created_at
- **WHEN** user "u-1" has two submissions created at t1 and t2 with t2 later than t1 and the store is asked for the latest of "u-1"
- **THEN** it returns the submission created at t2, whatever the insertion order
- **VERIFIED BY**: `verification` `internal/store` `TestPostgresLatestByCreatedAt`

#### Scenario: A user with no submission reports PENDING without a badge
- **WHEN** GetVerificationStatus runs for a user who never submitted
- **THEN** the response status is PENDING and the badge is not granted
- **VERIFIED BY**: `verification` `internal/verification` `TestGetStatusUnknownUserReturnsPending`

#### Scenario: Duplicate submission id is AlreadyExists
- **WHEN** the store inserts two submissions with the same id and the error goes through the rpc error table
- **THEN** the caller receives `AlreadyExists` and the message does not contain the id
- **VERIFIED BY**: `verification` `internal/rpc` `TestDuplicateIDIsAlreadyExists`

#### Scenario: Boot never migrates
- **WHEN** `Run` starts against an unmigrated Postgres
- **THEN** no table of the service exists and `schema_migrations` is empty
- **VERIFIED BY**: `verification` `internal/app` `TestRunDoesNotMigrate`

## REMOVED Requirements

### Requirement: The database is mandatory and boot fails without it

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "verification needs its database at boot and never migrates" keeps what is still true; the runner and the roles are in `go-root-module`.
