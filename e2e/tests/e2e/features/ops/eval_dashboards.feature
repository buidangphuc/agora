@eval_dashboards @observability @admin
Feature: LLM eval dashboards in Grafana
  The "LLM eval" Grafana folder is provisioned as code over the read-only eval_dash views and Prometheus guard
  metrics. The scenario recreates grafana, so it runs in the serial lane.

  @destructive
  Scenario: A fresh stack loads every dashboard
    Given grafana runs on empty storage
    When 30 seconds have passed after grafana health answers 200
    Then the LLM eval folder lists exactly the six dashboards l1-pass-rate, judge-pass-rate, judge-human-alignment, labeler-reliability, inline-guard and ab-arms
    And the grafana log has no error line that mentions provisioning
    When grafana restarts on the same storage
    Then the LLM eval folder holds exactly six dashboards with distinct uids and titles
    When the eval-db datasource health is requested
    Then grafana answers 200 with status OK
