## MODIFIED Requirements

### Requirement: Holds are persisted in a migration-managed table

The initial migration SHALL create `flash_sale_holds` with `UNIQUE(reservation_id)`, an `expires_at` column set to creation time plus 15 minutes, a foreign key to `flash_sale_campaigns(id)`, and its down migration SHALL drop it. The service SHALL never migrate at boot; the migration image of its context applies the files of `contexts/growth/migrations/promotion`. The service SHALL return a generic `INTERNAL` error when the store fails and SHALL NOT reserve in that case. Database tests SHALL run against a real Postgres and SHALL fail, not skip, when none is available under `make check`; a database test that reports SKIP SHALL fail the gate.

#### Scenario: Migration applies and rolls back
- **WHEN** the up, down and up migrations are applied in order on an empty database
- **THEN** each step succeeds, the table exists after the first and third step, and does not exist after the second
- **VERIFIED BY**: `promotion` `internal/store` `TestPostgresFlashHoldMigrationRoundTrip`

#### Scenario: A store failure is a generic internal error
- **WHEN** the hold repository returns an error during reserve
- **THEN** the call returns `INTERNAL` with the message `internal error`, no hold exists, and the repository error text is absent from the response
- **VERIFIED BY**: `promotion` `internal/rpc` `TestFlashHoldStoreFailureIsInternal`

#### Scenario: A missing database fails the database tests under make check
- **WHEN** `GO_SDK_REQUIRE_DOCKER=1` is set and no Docker daemon or `PROMOTION_TEST_DATABASE_URL` is available
- **THEN** `TestPostgresFlashHoldMigrationRoundTrip` fails and is not reported as skipped
- **VERIFIED BY**: `promotion` `internal/store` `TestDatabaseTestsFailWithoutDockerWhenRequired`
