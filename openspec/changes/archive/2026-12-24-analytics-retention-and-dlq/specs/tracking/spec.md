## ADDED Requirements

### Requirement: Tracking events are deleted after 13 months

The `analytics` consumer process SHALL delete every `tracking_events` row whose `occurred_at` is older than `TRACKING_RETENTION_MONTHS` calendar months (default 13, by the UTC clock; when the target month has no such day, the cutoff is its last day), once at start and then every 24 hours. It SHALL refuse to start when the setting is not above 0. The deletion SHALL run in the process that holds the DuckDB file, in one transaction with the deletion of old GA4 sessions (capability `ga4-export-import`), and SHALL NOT change `order_facts`, `engagement_facts`, `listing_sellers` or `erased_users`. A failed deletion SHALL be logged and tried again at the next run, without stopping the consumers. Each run SHALL log how many rows it deleted, without an id. The Parquet export rewrites whole files, so the next successful export after a deletion SHALL NOT hold the deleted rows.

#### Scenario: An event past the retention period leaves the table and the next export
- **WHEN** the warehouse holds a tracking event that is 13 months and 1 day old and one that is 12 months old, the retention job runs and the next export is written
- **THEN** the table and `tracking_events.parquet` hold only the event of 12 months
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingDeletesOldEventsFromTableAndExport`

#### Scenario: The cutoff at a month end stays in the target month
- **WHEN** the retention job runs on 31 March 2027, and on 31 March 2025, with a period of 13 months
- **THEN** the cutoff is 28 February 2026, and 29 February 2024, at the same time of day
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/retention_test.go` `TestRetentionCutoffStaysInTheTargetMonth`

#### Scenario: Business facts are not touched by the retention job
- **WHEN** the retention job runs on a warehouse with an order fact and an engagement fact that are 14 months old
- **THEN** both rows are unchanged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingKeepsBusinessFacts`

#### Scenario: The consumer deletes old events when it starts
- **WHEN** the consumer starts on a DuckDB file that holds a tracking event and a GA4 session that are 14 months old, and Kafka is unreachable
- **THEN** both rows are deleted and a later export does not hold the event
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/retention_test.go` `TestConsumerDeletesOldTrackingDataAtStart`

#### Scenario: A failed deletion changes nothing
- **WHEN** the deletion of the GA4 sessions fails after the tracking events were deleted in the same run
- **THEN** the run returns an error and every tracking event is still in the table
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/retention_test.go` `TestPurgeTrackingRollsBackAsAWhole`

#### Scenario: The retention period must be above 0
- **WHEN** the settings are loaded without `TRACKING_RETENTION_MONTHS`, then with `0`, then with `-1`
- **THEN** the first load gives 13 and the other two fail with an error naming the key
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config/retention_test.go` `TestTrackingRetentionMonths`
