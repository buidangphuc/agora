## ADDED Requirements

### Requirement: Imported GA4 sessions follow the retention of tracking events

The retention job of capability `tracking` SHALL delete every `ga4_sessions` row whose session start `ts` is older than `TRACKING_RETENTION_MONTHS` months. The daily totals (`ga4_events_daily`) and the import ledger (`ga4_import_runs`) hold no visitor id and SHALL stay. A day older than the retention period that is imported by hand SHALL lose its sessions at the next run of the job.

#### Scenario: A GA4 session past the retention period is deleted
- **WHEN** `ga4_sessions` holds a session that started 13 months and 1 day ago and one that started 12 months ago, with their daily totals and import runs, and the retention job runs
- **THEN** only the session of 12 months is left, and the daily totals and import runs are unchanged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingDeletesOldGA4Sessions`

#### Scenario: A failed run keeps the old GA4 sessions
- **WHEN** the deletion of the tracking events fails in a run that also has an old session to delete
- **THEN** the run returns an error and the session is not deleted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingKeepsSessionsWhenEventsFail`
