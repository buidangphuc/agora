@ai @buyer @destructive @needsModelserveOverlay @assistant_guard
Feature: Guard decisions and arm replies are exported as Prometheus metrics and traced (change eval-inline-guard)
  team-ai's /metrics endpoint is scraped from inside the team-ai container before and after scripted calls
  (llm-fake judge scripts); traces are read from llm-fake's Langfuse ingestion. Serial lane: counters are
  process-global, so each scenario asserts a delta on its own label set.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings
    And a buyer exists

  Scenario: A passing reply counts as pass
    Given the metric eval_guard_decisions_total with feature "price" mode "hold" outcome "pass" is recorded
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then that metric increased by 1
