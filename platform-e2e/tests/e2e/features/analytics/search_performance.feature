@analytics @admin @search
Feature: Analytics reports search performance per model version
  AnalyticsQueryService/GetSearchPerformance reports impressions, clicks and attributed purchases of
  placement search_results per model version, admin only. Each scenario posts beacons under its own
  fresh model version so its rows are isolated from other tests. Scenarios are named after the
  `#### Scenario:` titles of change search-attribution (spec search-attribution).

  Scenario: CTR per model version
    Given the seeded admin for search performance
    When a visitor posts 10 item impressions and 2 clicks under one model version and 10 item impressions and 1 click under another
    Then the admin's search performance report has a row with ctr 0.2 for the first and ctr 0.1 for the second
