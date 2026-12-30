@ops @observability @admin
Feature: Admin cockpit shows live per-service metrics from Prometheus
  As an admin, the /admin/cockpit HUD reflects real per-service RED metrics
  sourced from Prometheus through the gateway's shaped, read-only proxy —
  never the old math/rand stub and never raw Prometheus in the browser. The
  cockpit needs insight.view, which the seeded admin holds as the owner.

  Scenario: Cockpit reflects real request activity
    Given an admin is logged in
    And traffic has been driven through the gateway to the search service
    When an admin opens the "admin cockpit" page
    Then the observability HUD is visible
    And the cockpit metrics show a non-zero Prometheus-sourced RPS for the search service
