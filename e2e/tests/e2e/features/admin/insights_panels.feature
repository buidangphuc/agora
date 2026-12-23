@admin @analytics
Feature: Admin cockpit insight panels
  The cockpit at /admin/cockpit shows four aggregate panels (placements, retention, experiments,
  AI surfaces) read from the analytics reports through the gateway. Data is seeded through the
  real tracking collector and real orders; each scenario uses its own model version or flag key.
  Scenario titles for the e2e-verified spec scenarios belong to change admin-insights-panels.

  Scenario: Admin sees all four panels
    Given an admin is logged in
    And home_feed impressions served by two different model versions were tracked
    And 3 buyers signed up this week
    When the admin opens the insights cockpit
    Then the four insight panels are present on the page
    And the placements panel lists one row per model version with its stored value verbatim
    And the retention panel shows a row for this week's cohort with a size of at least 3 and percentage cells
