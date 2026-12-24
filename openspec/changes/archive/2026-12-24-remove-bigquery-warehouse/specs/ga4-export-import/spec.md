## MODIFIED Requirements

### Requirement: The import runs inside the consumer process
The analytics consumer process SHALL run the GA4 import once per day for the previous UTC date (time configurable, `GA4_IMPORT_AT`, default `03:30` UTC) using its already-open DuckDB writer, so no second process writes to the warehouse. It SHALL expose an internal, cluster-only trigger `POST /internal/ga4import?date=YYYY-MM-DD` on the consumer's internal HTTP listener (`METRICS_ADDR`, `:9109`; not routed through the gateway) that runs the import synchronously and returns 200 with the row count, 4xx for an invalid date, and 5xx with the date in the body on failure (for example a missing export table). The CLI `/ga4import --date` SHALL be a thin client of that trigger at `GA4_IMPORT_TRIGGER_URL`: exit 0 on 200, non-zero with the error text on stderr otherwise. When `GA4_EXPORT_DATASET` is empty and `MOCK_DATA` does not name `ga4export`, the scheduled run and the trigger SHALL be no-ops returning 200 with rows = 0.

#### Scenario: The import runs inside the consumer without a second writer
- **WHEN** the consumer holds the warehouse writer and `POST /internal/ga4import?date=D` is called for a fixture date with `MOCK_DATA=ga4export`
- **THEN** the response is 200 with the row count, `ga4_sessions` holds the rows for D, and no second warehouse connection is opened
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestTriggerImportsFixtureDateThroughTheConsumerWriter_TheImportRunsInsideTheConsumerWithoutASecondWriter`

#### Scenario: The internal trigger is not exposed through the gateway
- **WHEN** the gateway route table and the `analytics` gitops manifests are inspected
- **THEN** no gateway route maps to `/internal/ga4import` and the metrics/trigger port has no Ingress or public Service exposure
- **VERIFIED BY**: e2e/scripts/tests/test_gitops_ga4.py

#### Scenario: An invalid date is rejected by the trigger
- **WHEN** `POST /internal/ga4import?date=not-a-date` is called
- **THEN** the response is a 4xx and `ga4_sessions` is unchanged
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestTriggerRejectsInvalidDateWith4xx_AnInvalidDateIsRejectedByTheTrigger`

#### Scenario: A failed import returns 5xx with the date
- **WHEN** the trigger is called for a date whose export table does not exist
- **THEN** the response is 5xx with the date in the body and the CLI exits non-zero with that text on stderr
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestTriggerReturns5xxWithDateWhenExportTableMissing_AFailedImportReturns5xxWithTheDate`

#### Scenario: The CLI reads the trigger address from settings
- **WHEN** the CLI runs with `GA4_IMPORT_TRIGGER_URL` set to a stub that answers 200
- **THEN** the stub receives one POST and the CLI exits 0
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestCLICallsTriggerAndExitsZeroOn200_TheImportRunsInsideTheConsumer`

## REMOVED Requirements

### Requirement: ga4_sessions is part of the parity-checked warehouse schema

**Reason**: The BigQuery writer is deleted, so there is no second adapter to compare.

**Migration**: Replaced by "ga4_sessions follows one schema" in this capability, with the scenarios about DuckDB unchanged.

## ADDED Requirements

### Requirement: ga4_sessions follows one schema
`GA4SessionsSchema` SHALL be the single source of the `ga4_sessions` columns, including `export_date` (DATE, the key for the idempotent replace) and `ended_at` (TIMESTAMP, last GA4 event of the session); the DuckDB writer SHALL derive its DDL from it and SHALL create or migrate the table with `ADD COLUMN IF NOT EXISTS`.

#### Scenario: Schema parity holds
- **WHEN** the `ga4_sessions` columns of a DuckDB file are compared with `GA4SessionsSchema`
- **THEN** names, order and types match with zero differences
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/ga4_test.go` `TestSchemaParityHolds_DuckDBGA4TablesMatchSchemas`

#### Scenario: ga4_sessions carries export_date
- **WHEN** the job imports dates D1 and D2 and then re-imports D1
- **THEN** every row has a non-null `export_date`, rows of D2 are unchanged and D1 rows equal the re-import result
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/ga4import_test.go` `TestReRunningTheSameDateIsIdempotent`

#### Scenario: Migration is idempotent
- **WHEN** the adapter opens a database that already has `ga4_sessions` twice in a row
- **THEN** both opens succeed and the column list is unchanged
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/ga4_test.go

#### Scenario: A migration failure is surfaced
- **WHEN** DuckDB refuses a statement of the schema migration
- **THEN** opening the warehouse fails with an error that names the statement and no later statement runs
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/schema_test.go` `TestEnsureSchema_StopsAtTheFailingStatementAndNamesIt`
