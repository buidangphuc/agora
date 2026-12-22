@tracking @analytics @admin
Feature: Admins can read a tracking data quality report
  AnalyticsQueryService/GetTrackingQualityReport summarises the tracking stream over a window:
  per-type counts, ingest lag, freshness, the sink counters and a status. It is admin-only at
  the edge (analytics-data-quality).

  Scenario: Fresh views appear in the report
    Given the seeded admin
    When a visitor posts three views of a listing and the admin reads the report for the last hour
    Then the view count is at least 3, the latest ingest time is within the last 5 minutes, and the status is not degraded for stale
