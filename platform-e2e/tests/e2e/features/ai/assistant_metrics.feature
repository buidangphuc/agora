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

  Scenario: A regenerated pass is counted
    Given the metric eval_guard_decisions_total with feature "price" mode "hold" outcome "regenerated_pass" is recorded
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+pass"
    Then that metric increased by 1

  Scenario: A safe answer is counted
    Given the metric eval_guard_decisions_total with feature "cod" mode "hold" outcome "safe_answer" is recorded
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then that metric increased by 1

  Scenario: A guard error is counted
    Given the metric eval_guard_decisions_total with feature "stock" mode "hold" outcome "guard_error" is recorded
    When the buyer asks "LISTING còn hàng không" and the judge script is "slow5"
    Then that metric increased by 1

  Scenario: A flag failure is counted
    Given the metric eval_guard_decisions_total with feature "general" mode "flag" outcome "fail" is recorded
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then that metric increased by 1

  Scenario: Judge latency is observed
    Given the metric eval_guard_duration_seconds_count with feature "price" mode "hold" is recorded
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then that metric increased by 1

  Scenario: Regeneration latency is observed
    Given the metric eval_guard_regenerate_duration_seconds_count with feature "price" mode "hold" is recorded
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+pass"
    Then that metric increased by 1

  Scenario: Replies are counted per arm
    Given the arm flag assigns every buyer to treatment
    And the metric eval_assistant_replies_total with arm "treatment" is recorded
    When the buyer asks "LISTING giá bao nhiêu"
    Then that metric increased by 1

  Scenario: Metrics carry no user label
    When the buyer asks "LISTING giá bao nhiêu"
    Then the metrics scrape does not contain the buyer's principal id
    And the metrics scrape contains "eval_assistant_replies_total"

  Scenario: Every reply carries the assistant tag
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace of the reply carries tag "assistant"

  Scenario: The trace carries the arm tag
    Given the arm flag assigns every buyer to treatment
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace of the reply carries tag "arm:treatment"

  Scenario: The trace carries feature metadata
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "feature" equals "price"

  Scenario: A guard failure is recorded in metadata
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+fail"
    Then the trace metadata "guard_verdict" equals "fail"

  Scenario: A guard error is recorded in metadata
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "slow5"
    Then the trace metadata "guard_verdict" equals "error"

  Scenario: Tracing failure does not fail the reply
    Given team-ai runs with the assistant guard overlay and Langfuse ingestion unreachable
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the RPC answers with status OK and the unchanged reply
    And the judge received exactly 1 requests
