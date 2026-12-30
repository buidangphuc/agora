# ga4-export-import Specification

## Purpose
Imports the daily GA4 export into the warehouse and joins GA4 sessions to first-party tracking events.

## Requirements

### Requirement: The daily GA4 import builds ga4_sessions idempotently
The GA4 import job SHALL, for one export date, read the GA4 export `events_<date>` (BigQuery from `GA4_EXPORT_DATASET`, or, when `MOCK_DATA` names `ga4export`, a Parquet fixture with the GA4 export schema from `GA4_EXPORT_FIXTURE_DIR`) and replace all `ga4_sessions` rows with `export_date` = D (`DELETE WHERE export_date = D`, then insert) with one row per (`user_pseudo_id`, `session_id`) holding `export_date`, `source`, `medium`, `campaign`, `landing_page`, `ts` (first GA4 event of the session) and `ended_at` (last GA4 event ts of the session). The replace SHALL be atomic. `landing_page` SHALL contain no query string. When the source has no table for the date, the job SHALL fail without modifying `ga4_sessions`.

#### Scenario: Import of a fixture day produces sessions
- **WHEN** the job runs with `MOCK_DATA=ga4export` for a fixture date containing 3 sessions of 2 distinct `user_pseudo_id`s
- **THEN** `ga4_sessions` holds exactly 3 rows for that date, each with non-empty `source`, `medium` and `session_id`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/ga4import_test.go` `TestImportOfAFixtureDayProducesSessions`; `contexts/analytics/analytics/internal/ga4import/importer_test.go` `TestTriggerImportsFixtureDateThroughTheConsumerWriter_TheImportRunsInsideTheConsumerWithoutASecondWriter`; `contexts/analytics/analytics/internal/ga4import/cli_test.go` `TestCLICallsTriggerAndExitsZeroOn200_TheImportRunsInsideTheConsumer`

#### Scenario: Import of 5M rows meets the time budget
- **WHEN** the job runs for a fixture date with 5,000,000 GA4 event rows
- **THEN** it finishes in 10 minutes or less and records an import run with that export date
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestImportOf5MRowsMeetsTheTimeBudget`

#### Scenario: Re-running the same date is idempotent
- **WHEN** the job runs twice for the same export date
- **THEN** the `ga4_sessions` row count and content for that date are identical after both runs
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestReRunningTheSameDateIsIdempotent`

#### Scenario: A missing export table fails without changing data
- **WHEN** the job runs for a date whose export table does not exist
- **THEN** the job exits with an error naming the date and the `ga4_sessions` rows of other dates are unchanged
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestMissingExportTableFailsWithoutChangingData`

#### Scenario: Landing page query strings are removed
- **WHEN** a fixture session has `page_location` `https://agora.test/p/1?email=a@b.com&utm_source=x`
- **THEN** the stored `landing_page` equals `https://agora.test/p/1`
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestLandingPageQueryStringsAreRemoved`

#### Scenario: Empty day is a valid import
- **WHEN** the export table for a date exists with zero events
- **THEN** the job succeeds, writes zero rows for that date and records an import run with rows = 0
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestEmptyDayIsAValidImport`

### Requirement: The tracking consumer persists ga_client_id and consent
The analytics tracking consumer SHALL persist `TrackingEvent.ga_client_id` (field 25) and `TrackingEvent.consent` (field 26, `ConsentState`) into `tracking_events` as the columns `ga_client_id`, `consent_version`, `consent_analytics`, `consent_marketing` and `consent_personalization`. Both the DuckDB and BigQuery adapters SHALL add these columns additively (`ADD COLUMN IF NOT EXISTS`) from the same schema source. The consumer SHALL store `ga_client_id` as an empty string when `consent.analytics` is false. A payload without field 26 SHALL be stored with `consent_version` 0 and all three consent flags false.

#### Scenario: Consent and client id are persisted
- **WHEN** the consumer handles a tracking event with `ga_client_id` `111.222` and consent version 1, analytics true, marketing false, personalization true
- **THEN** the stored row has `ga_client_id` `111.222`, `consent_version` 1, `consent_analytics` true, `consent_marketing` false and `consent_personalization` true
- **VERIFIED BY**: contexts/analytics/analytics/internal/events/tracking_test.go

#### Scenario: Client id is blanked without analytics consent
- **WHEN** the consumer handles a tracking event with `ga_client_id` `111.222` and `consent.analytics` false
- **THEN** the stored row has an empty `ga_client_id` and `consent_analytics` false
- **VERIFIED BY**: contexts/analytics/analytics/internal/events/tracking_test.go

#### Scenario: A legacy payload without consent is stored as no consent
- **WHEN** the consumer handles a tracking event that has no field 26
- **THEN** the stored row has `consent_version` 0, all three consent flags false and an empty `ga_client_id`
- **VERIFIED BY**: contexts/analytics/analytics/internal/events/tracking_test.go

### Requirement: tracking_events_attributed joins first-party events to GA4 sessions
The view `tracking_events_attributed` SHALL expose every row of `tracking_events_resolved` plus `source`, `medium`, `campaign` and `landing_page`, joined where `tracking_events.ga_client_id = ga4_sessions.user_pseudo_id` (`ga_client_id` stored without the `GA1.1.` prefix) and the event time falls in the session. A session window is [`ts`, min(next session `ts` of the same `user_pseudo_id`, `ended_at` + 30 min)). Events without a match, or with empty `ga_client_id`, SHALL be kept with `source`='(none)'. The view SHALL NOT multiply rows when a client has several sessions.

#### Scenario: An event with a matching client id is attributed
- **WHEN** a tracked view carries `ga_client_id` `111.222` and `ga4_sessions` has a session for `111.222` with source `google`, medium `cpc`
- **THEN** that event row in `tracking_events_attributed` has source `google` and medium `cpc`
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/attributed_test.go

#### Scenario: An event outside any session is unattributed
- **WHEN** a tracked event has a matching `ga_client_id` but occurs 2 hours after the end of that client's last session
- **THEN** the view returns that event exactly once with source `(none)`
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/attributed_test.go

#### Scenario: Session end is bounded by the next session or 30 minutes after ended_at
- **WHEN** a client has session A (`ts` 10:00, `ended_at` 10:15) and session B (`ts` 10:20, `ended_at` 10:30), and events at 10:18, 10:25 and 11:30
- **THEN** the 10:18 event is attributed to A (window 10:00 to 10:20), the 10:25 event to B (window 10:20 to 11:00) and the 11:30 event has source `(none)`
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/attributed_test.go

#### Scenario: ga4_sessions stores ended_at
- **WHEN** a fixture session has GA4 events at 10:00, 10:07 and 10:15
- **THEN** its row has `ts` 10:00 and `ended_at` 10:15
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/ga4import_test.go` `TestImportOfAFixtureDayProducesSessions`

#### Scenario: An event without a client id is kept as unattributed
- **WHEN** a tracked view has an empty `ga_client_id`
- **THEN** the view returns that event exactly once with source `(none)`
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/attributed_test.go

#### Scenario: A client with two sessions does not duplicate events
- **WHEN** `ga4_sessions` holds two sessions for one client id and the client has 5 events
- **THEN** the view returns exactly 5 rows for that client
- **VERIFIED BY**: contexts/analytics/analytics/internal/warehouse/duckdb/attributed_test.go

### Requirement: Ops can read the funnel split by acquisition channel
`AnalyticsQueryService.GetChannelFunnel` (admin-only, provided by `ga4-consent-contract`; request: `from`, `to` (Timestamp) + optional `seller_id`; response `repeated ChannelFunnelRow rows` of `{source, medium, campaign, impressions, views, adds, begin_checkouts, purchases}` int64) SHALL return impressions, views, adds, begin_checkouts and purchases (distinct `transaction_id`) per (`source`, `medium`, `campaign`) over a window, computed from `tracking_events_attributed`. Orders and revenue figures, if shown, SHALL come only from `order_facts`; no query SHALL sum revenue from GA4 data. It SHALL require the permission `insight.view`; the gateway SHALL gate it at the edge. Over a 30-day window it SHALL answer with p95 latency under 2 s.

#### Scenario: A seller filter narrows the funnel
- **WHEN** an admin requests the channel funnel with `seller_id` = S for events of sellers S and T
- **THEN** every returned count includes only events of seller S
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/channel_funnel_test.go

#### Scenario: Counts are split by channel
- **WHEN** an admin requests the channel funnel for seeded events of two campaigns, 4 views for `spring` and 2 for `summer`
- **THEN** `rows` has a `spring` ChannelFunnelRow with `views` = 4 and a `summer` row with `views` = 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_CountsAreSplitByChannel`

#### Scenario: Funnel query meets p95 latency
- **WHEN** an admin calls `GetChannelFunnel` 100 times with `from`/`to` spanning a 30-day window seeded with 1,000,000 `tracking_events`
- **THEN** the p95 latency is under 2 seconds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_FunnelQueryMeetsP95Latency`

#### Scenario: A window with no events returns no rows
- **WHEN** an admin requests the channel funnel for a window with no events
- **THEN** `rows` is empty and the call succeeds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_AWindowWithNoEventsReturnsNoRows`

#### Scenario: An invalid window is rejected
- **WHEN** an admin requests the channel funnel with `from` later than `to`
- **THEN** the call fails with `invalid_argument`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_wire_test.go` `TestChannelFunnel_AnInvalidWindowIsRejected_Wire`

#### Scenario: Only admins can read the channel funnel
- **WHEN** an anonymous client and then a logged-in buyer request the channel funnel through the gateway
- **THEN** the gateway answers HTTP 401 and then HTTP 403, and a direct call without permission `insight.view` returns PERMISSION_DENIED with no rows
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_test.go` `TestOnlyAdminsCanReadTheChannelFunnel_EdgeRejects`

#### Scenario: Revenue is never read from GA4 data
- **WHEN** `ga4_sessions` and `ga4_events_daily` hold purchase values and `order_facts` holds a different total
- **THEN** every revenue query returns the `order_facts` total
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/channel_funnel_test.go

### Requirement: The import runs inside the consumer process
The analytics consumer process SHALL import missing GA4 days using its already-open DuckDB writer, so no second process writes to the warehouse. A day is missing when it is one of the 7 UTC dates before today and has no row in `ga4_import_runs`; yesterday SHALL count only from `GA4_IMPORT_AT` on (`HH:MM` UTC, default `03:30`). At start and then once an hour the process SHALL import every missing day, oldest first; a day that takes longer than 8 minutes in a pass SHALL count as failed; a day that fails SHALL NOT stop the others, SHALL be tried again by the next pass, and one WARN per pass SHALL list the days that are still missing. A `GA4_IMPORT_AT` that is not `HH:MM` SHALL stop the start. The process SHALL expose the trigger `POST /internal/ga4import?date=YYYY-MM-DD` only on its own listener at `GA4_IMPORT_TRIGGER_ADDR` (default `127.0.0.1:9110`), which SHALL be a loopback IP address with a port, or the start fails. The trigger SHALL NOT be served on `METRICS_ADDR`, and an empty `METRICS_ADDR` SHALL NOT switch it off. It SHALL run the import synchronously and return 200 with the row count, 4xx for an invalid date and for today or a later date (UTC), and 5xx with the date in the body on failure (for example a missing export table). The CLI `/ga4import --date` SHALL be a thin client of that trigger and build its URL from `GA4_IMPORT_TRIGGER_ADDR`: exit 0 on 200, non-zero with the error text on stderr otherwise. When `GA4_EXPORT_DATASET` is empty and `MOCK_DATA` does not name `ga4export`, a pass SHALL do nothing and the trigger SHALL be a no-op returning 200 with rows = 0.

#### Scenario: The import runs inside the consumer without a second writer
- **WHEN** the consumer holds the warehouse writer and `POST /internal/ga4import?date=D` is called for a fixture date with `MOCK_DATA=ga4export`
- **THEN** the response is 200 with the row count, `ga4_sessions` holds the rows for D, and no second warehouse connection is opened
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestTriggerImportsFixtureDateThroughTheConsumerWriter_TheImportRunsInsideTheConsumerWithoutASecondWriter`

#### Scenario: The internal trigger is not exposed through the gateway
- **WHEN** the gateway route table and the `analytics` gitops manifests are inspected
- **THEN** no gateway route maps to `/internal/ga4import`, and the trigger port 9110 is in no Service, no container port and no Ingress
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
- **WHEN** the CLI runs with `GA4_IMPORT_TRIGGER_ADDR` set to the address of a stub that answers 200
- **THEN** the stub receives one POST on `/internal/ga4import` and the CLI exits 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/cli_test.go` `TestCLIReadsTriggerAddressFromSettings_TheCLIReadsTheTriggerAddressFromSettings`

#### Scenario: The metrics address does not serve the import trigger
- **WHEN** `POST /internal/ga4import?date=2024-03-05` is sent to `METRICS_ADDR`
- **THEN** the response is 404, and `GET /metrics` on the same address is 200
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/ga4_import_test.go` `TestImportTriggerIsNotServedOnTheMetricsAddress`

#### Scenario: The CLI imports through the loopback listener
- **WHEN** `METRICS_ADDR` is empty and the CLI runs for a fixture date in the environment of the consumer
- **THEN** the CLI exits 0 and the date has its sessions and one import run
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/ga4_import_test.go` `TestCLIImportsThroughTheLoopbackListenerWithoutAMetricsAddress`

#### Scenario: An import trigger address that is not loopback is refused
- **WHEN** the service starts with `GA4_IMPORT_TRIGGER_ADDR` empty, `:9110`, `0.0.0.0:9110` or `10.0.0.5:9110`
- **THEN** it exits with an error that names the setting
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/ga4_import_test.go` `TestImportTriggerAddressMustBeALoopbackAddress`

#### Scenario: An invalid import time is refused
- **WHEN** the service starts with `GA4_IMPORT_AT=25:00`
- **THEN** it exits with an error that names the setting
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/ga4_import_test.go` `TestInvalidImportTimeIsRefusedAtStartup`

#### Scenario: The trigger refuses a day that is not over
- **WHEN** the trigger is called for today and for tomorrow (UTC), with an export for both
- **THEN** both responses are 400 with the date, no import run is recorded, and a call for yesterday returns 200
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/catchup_test.go` `TestTriggerRefusesADayThatIsNotOver`

#### Scenario: Missing days are the days without a run
- **WHEN** the 7 days before today have runs except the days 5, 3, 2 and 1 days ago
- **THEN** the missing days are these four, oldest first, and before `GA4_IMPORT_AT` yesterday is not one of them
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/catchup_test.go` `TestMissingDaysAreTheDaysWithoutARunOldestFirst`

#### Scenario: A failed day is imported by a later pass
- **WHEN** the export of one missing day does not exist in the first pass and exists in the second
- **THEN** the first pass imports the other days and logs one WARN with the failed date, and after the second pass that day has its sessions and one import run
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/catchup_test.go` `TestAFailedDayIsImportedByALaterPass`

#### Scenario: A day that hangs does not stop the other days
- **WHEN** the source of the oldest missing day answers nothing until the time limit of the day, and the later days have an export
- **THEN** the pass imports the later days and logs one WARN that lists only the hanging day
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/catchup_test.go` `TestADayThatHangsDoesNotStopTheOtherDays`

#### Scenario: A restart imports the days of the downtime
- **WHEN** the consumer starts and two days of the last week have an export and no import run
- **THEN** both days are imported without the CLI
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/ga4_import_test.go` `TestARestartImportsTheDaysOfTheDowntime`

#### Scenario: A pass does nothing when unconfigured
- **WHEN** a pass runs with no dataset and no mock data, while the fixture directory holds a day
- **THEN** nothing is imported or recorded and nothing is logged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/catchup_test.go` `TestAPassDoesNothingWhenUnconfigured_TheJobIsANoOpWhenUnconfigured`

### Requirement: The import is deployed with disabled-by-default configuration
`gitops` SHALL set `GA4_EXPORT_DATASET`, `GA4_IMPORT_AT` and `GA4_RECONCILE_MAX_DIFF_RATIO` on the `analytics` consumer Deployment (no CronJob), SHALL NOT set `MOCK_DATA` there, and SHALL keep the metrics port cluster-internal, and SHALL NOT name the trigger port in a Service or a container port; when `GA4_EXPORT_DATASET` is unset in `local` or `test` and `MOCK_DATA` does not name `ga4export`, the import SHALL return success with rows = 0 without reading anything, in `staging` and `prod` an unset `GA4_EXPORT_DATASET` SHALL fail `config.Load`, and it SHALL never read fixtures there because `MOCK_DATA` is refused; when `GA4_EXPORT_DATASET` is set and `MOCK_DATA` does not name `ga4export`, the import SHALL query BigQuery in every `ENV` and a missing table fails the run; when `MOCK_DATA` names `ga4export` (local or test only) the fixture source is used even if `GA4_EXPORT_DATASET` is set.

#### Scenario: The job is a no-op when unconfigured
- **WHEN** the scheduled run or the trigger executes with `ENV=local`, `GA4_EXPORT_DATASET` unset and `MOCK_DATA` unset
- **THEN** it returns 200 (CLI exit 0) with rows = 0 and writes zero rows
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestTriggerIsANoOpWhenUnconfigured_TheJobIsANoOpWhenUnconfigured`

#### Scenario: Invalid threshold is rejected at startup
- **WHEN** the consumer or the CLI starts with `GA4_RECONCILE_MAX_DIFF_RATIO=-1`
- **THEN** it exits with a non-zero status and an error naming the setting
- **VERIFIED BY**: `analytics` `internal/ga4import` `TestInvalidThresholdIsRejectedAtStartup`

#### Scenario: The deployed manifest does not set mock data
- **WHEN** `infra/gitops/platform/analytics/consumer.yaml` is parsed
- **THEN** no container env entry is named `MOCK_DATA` or `GA4_EXPORT_SOURCE`
- **VERIFIED BY**: e2e/scripts/tests/test_gitops_ga4.py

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
