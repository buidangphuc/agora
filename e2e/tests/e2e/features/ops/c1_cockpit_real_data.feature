@observability @admin
Feature: The cockpit renders real data for admins and honest empty states otherwise
  ops-cockpit-real-data: the HUD shows what the gateway returns, with real Jaeger traces,
  and says "Chưa có dữ liệu" instead of fabricating a figure.

  Scenario: An admin sees the cockpit
    Given an admin is logged in
    When an admin opens the "admin cockpit" page
    Then the cockpit page renders the figures the gateway returns for that admin
    Given views were tracked and the tracking quality report counts them
    When the admin opens the cockpit tracking quality panel
    Then the "Tracking data quality" panel shows a status and a view count of at least 1

  Scenario: A real request appears as a trace
    Given an admin is logged in
    And traffic has been driven through the gateway to the search service
    When the cockpit endpoint is called as the admin
    Then within 90 seconds recent_traces contains a trace that opens in the Jaeger UI
