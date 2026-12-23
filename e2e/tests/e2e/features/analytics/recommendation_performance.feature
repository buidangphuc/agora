@recommendations @analytics @admin
Feature: Admins can read recommendation performance per placement and model
  AnalyticsQueryService/GetRecommendationPerformance reports impressions, clicks and attributed
  conversions per (placement, model version) plus the fallback share per placement. It is
  admin-only at the edge (recsys-online-evaluation). Each scenario posts beacons under its own
  test-only placement id and model version so its rows are isolated from other tests.

  Scenario: Impressions and clicks are counted per placement and model
    Given the seeded admin for recommendation performance
    When a visitor posts 2 impressions of a recommendation row and 1 click on one of its listings with the same impressionId
    Then the admin's report for the last hour has a row for that placement and model with at least 1 impression, at least 2 item impressions and at least 1 click
