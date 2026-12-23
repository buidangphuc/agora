@analytics @admin
Feature: The three analytics reports are served through the gateway to admins only
  GetRetentionCohorts, GetExperimentReadout and GetAiSurfaceReport answer 200 to the seeded admin
  and 403 to a buyer or a seller. Scenario titles equal the `#### Scenario:` titles of change
  analytics-experiment-reports.

  Scenario: Admin reads each report through the gateway
    Given the seeded admin for experiment reports
    When the admin calls the three report procedures through the gateway
    Then each procedure answers HTTP 200 with its response field
