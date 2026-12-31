# tracking-data-quality Specification

## Purpose
Defines how `analytics` measures the health of the tracking stream (ingest counters, an admin-only quality report
with thresholds and an OK/DEGRADED status) and how the admin cockpit shows it.

## Requirements

### Requirement: The tracking sink counts what it absorbs

The `analytics` tracking sink SHALL record, per UTC hour, the number of messages it could not decode and the number of
events it skipped because a row with the same `event_id` already existed, in `tracking_ingest_counters`
(`hour`, `decode_failures`, `duplicates_skipped`). A counter write failure SHALL be logged and SHALL NOT block ingestion.

#### Scenario: A re-sent event is counted as a skipped duplicate

- **WHEN** a visitor posts the same view (same `eventId` and `anonymousId`) twice and the admin then reads the tracking
  quality report for the last hour
- **THEN** the report's `duplicates_skipped` is at least 1 higher than it was before the two posts
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Status`, `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestWriteCountsSkippedDuplicates`

### Requirement: Admins can read a tracking quality report

`AnalyticsQueryService/GetTrackingQualityReport` SHALL take a window of 1 to 168 hours (default 24). It SHALL return:
- per event type: the event count, the number of distinct `user_key`s from `tracking_events_resolved`, and, for view,
  click, add-to-cart and impression, the ratio of events with an empty `listing_id`;
- the p50 and p95 of `ingested_at - occurred_at` in seconds;
- the latest `ingested_at`;
- the summed `decode_failures` and `duplicates_skipped`;
- a status of `OK`, or `DEGRADED` with one or more reasons:
  - `stale` when the latest `ingested_at` is older than `TRACKING_STALE_AFTER_SECONDS`, or no event exists in the
    window;
  - `lagging` when the p95 lag exceeds `TRACKING_LAG_P95_MAX_SECONDS`;
  - `incomplete` when any listing-scoped ratio exceeds `TRACKING_MISSING_LISTING_MAX_RATIO`.

Rows with a null `ingested_at` (written before `tracking-ingest-integrity`) SHALL be excluded from the lag statistics. A
window outside 1–168 hours SHALL fail with `INVALID_ARGUMENT`. The RPC SHALL require the permission `insight.view`; the gateway SHALL
gate it at the edge.

#### Scenario: Fresh views appear in the report

- **WHEN** a visitor posts three views of a listing and the admin reads the report for the last hour
- **THEN** the view count is at least 3, the latest ingest time is within the last 5 minutes, and the status is not
  degraded for `stale`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestDuckDBTrackingQuality`; `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Status`; `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestIngestedAtIsSetByTheSinkClock`; `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Access`

#### Scenario: Views without a listing make the report incomplete

- **WHEN** a visitor posts 50 views without a `listingId` and the admin reads the report for the last hour
- **THEN** the view type's missing-listing ratio is above 0 and, if it exceeds the configured maximum, the status is
  `DEGRADED` with reason `incomplete`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Status`

#### Scenario: A window out of range is rejected

- **WHEN** the admin reads the report with a window of 500 hours
- **THEN** the call fails with `invalid_argument`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Window`

#### Scenario: Only admins can read the report

- **WHEN** an anonymous client and then a logged-in buyer call `GetTrackingQualityReport` through the gateway
- **THEN** the gateway answers HTTP 401 and then HTTP 403
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/quality_test.go` `TestGetTrackingQualityReport_Access`

### Requirement: The cockpit shows tracking data quality

The cockpit snapshot (`GET /api/admin/metrics`) SHALL carry a `tracking_quality` section with the report for the last
24 hours, or null when `analytics` cannot be reached. `/admin/cockpit` SHALL show a "Tracking data quality" panel with
the status, any reasons, the latest ingest time and the per-type counts. When the section is null, the panel SHALL say
the data is unavailable rather than show zeros.

#### Scenario: The admin sees the tracking quality panel

- **WHEN** the seeded admin opens `/admin/cockpit` after views were tracked
- **THEN** the "Tracking data quality" panel shows a status and a view count of at least 1
- **VERIFIED BY**: `apps/admin/src/features/admin/TrackingQualityPanel.test.tsx` `renders status, reasons, last ingest time and per-type rows`; `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitTrackingQuality`; `edge/gateway/internal/edge/cockpit_contract_test.go` `TestCockpitAnswerIsTheOneTheAdminAppReads`; `apps/admin/src/lib/gateway/cockpit.contract.test.tsx` `shows every figure of a complete answer`

#### Scenario: The panel says unavailable when analytics is down

- **WHEN** `analytics` is stopped and the admin opens `/admin/cockpit`
- **THEN** the "Tracking data quality" panel says the data is unavailable and shows no counts
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitTrackingQualityNull`, `apps/admin/src/features/admin/TrackingQualityPanel.test.tsx` `says unavailable and shows no counts`

### Requirement: Daily GA4 and first-party counts are reconciled
After each import, the system SHALL compare, per UTC day and per event type received by both pipelines (view, click, add-to-cart, begin_checkout), the GA4 count in `ga4_events_daily` with the first-party count in `tracking_events`. When the difference ratio `|ga4 - first_party| / max(first_party, 1)` exceeds `GA4_RECONCILE_MAX_DIFF_RATIO` for any type, `GetTrackingQualityReport` SHALL report status `DEGRADED` with reason `ga4_divergence` and the gauge `ga4_reconcile_diff_ratio{event_type}` SHALL be set so the alert rule in `gitops` fires. A day with no import run SHALL yield reason `ga4_missing` and no divergence value.

#### Scenario: Divergence beyond the threshold raises the alert
- **WHEN** GA4 reports 50 views and first-party reports 100 for a day and the threshold is 0.35
- **THEN** the report status is `DEGRADED` with reason `ga4_divergence` and the gauge for `view` equals 0.5
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4import/ga4import_test.go` `TestImportOfAFixtureDayProducesSessions`

#### Scenario: Divergence at the threshold does not alert
- **WHEN** GA4 reports 65 views and first-party reports 100 and the threshold is 0.35
- **THEN** the report contains no `ga4_divergence` reason
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go

#### Scenario: Zero first-party events are handled
- **WHEN** first-party reports 0 clicks and GA4 reports 3
- **THEN** the ratio equals 3 and the report contains `ga4_divergence` without a division error
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go

#### Scenario: A missing import is reported, not treated as divergence
- **WHEN** no import run exists for yesterday
- **THEN** the report carries reason `ga4_missing` and no `ga4_divergence` reason
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go` `TestReconcile_MissingImportIsReportedNotDivergence`, `contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go` `TestReconcile_DuckDBCountsSameUTCDayAndExcludesPurchase`

#### Scenario: A missing import adds a reason only
- **WHEN** no import run exists for yesterday and the stream is otherwise healthy
- **THEN** the report status stays `OK` and `reasons` contains `ga4_missing`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go` `TestReconcile_MissingImportAddsAReasonOnly`, `contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go` `TestReconcile_DuckDBCountsSameUTCDayAndExcludesPurchase`

#### Scenario: Reconciliation failure does not break the report
- **WHEN** reading `ga4_events_daily` fails
- **THEN** the report still returns the existing statuses and counts without GA4 reasons
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go

#### Scenario: Only admins see reconciliation reasons
- **WHEN** an anonymous client and then a logged-in buyer call `GetTrackingQualityReport` through the gateway
- **THEN** the gateway answers HTTP 401 and then HTTP 403
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/ga4_reconcile_test.go

### Requirement: The tracking report answers with enums

The tracking quality report SHALL give its verdict as `health`, its reasons as `issues` in the order of their words, and the type of
each row as `tracked_type`. A stored type outside the enum SHALL be `EVENT_TYPE_UNSPECIFIED` with its text kept.

#### Scenario: Typed codes: The report names health, issues and types
- **WHEN** an admin reads the report
- **THEN** `health`, `issues` and `tracked_type` say what the deprecated text says
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestTrackingQualityReportAnswersWithEnums`

#### Scenario: Typed codes: A missing import keeps the health OK
- **WHEN** no GA4 import ran and nothing else is wrong
- **THEN** `issues` holds `TRACKING_ISSUE_GA4_MISSING` and `health` is `TRACKING_HEALTH_OK`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestReconciliationIssuesAreEnumsAndAMissingImportKeepsHealthOK`

### Requirement: The cockpit writes the tracking quality from the typed fields

The gateway SHALL write `status`, `reasons` and `event_type` of `tracking_quality` from `health`, `issues` and `tracked_type`.
An unspecified or unknown health SHALL read `UNSPECIFIED`, never `OK`; an unspecified or unknown row type SHALL read `unspecified`.

#### Scenario: Typed codes: The cockpit writes the words of the typed report
- **WHEN** the report carries only the typed fields
- **THEN** `status`, `reasons` and `event_type` hold their words
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_typed_test.go` `TestCockpitTrackingQualityIsWrittenFromTheTypedFields`

#### Scenario: Typed codes: An unknown health never reads OK
- **WHEN** the health of the report is unspecified or not a value of the enum
- **THEN** the cockpit shows `UNSPECIFIED`
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_typed_test.go` `TestCockpitUnknownTrackingHealthNeverReadsOK`
