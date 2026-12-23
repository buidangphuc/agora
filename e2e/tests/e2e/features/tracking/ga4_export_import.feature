@tracking @analytics @overlay_ga4_fixture
Feature: GA4 export import, attributed channel funnel and reconciliation
  The daily ga4import job reads a GA4 export day (Parquet fixture with the GA4 export schema,
  MOCK_DATA=ga4export) into ga4_sessions, first-party events are attributed to those
  sessions by GA client id, ops read the funnel split by channel (admin only), and daily
  GA4 vs first-party counts are reconciled in the tracking quality report.

  Scenario: Import of a fixture day produces sessions
    Given a GA4 fixture day with 3 sessions of 2 distinct users
    When the ga4import job runs for the fixture date
    Then ga4_sessions holds exactly 3 rows for that date
    And every one of those rows has a source, a medium and a session id
