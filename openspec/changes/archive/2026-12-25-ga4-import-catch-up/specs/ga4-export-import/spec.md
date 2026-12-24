## MODIFIED Requirements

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
