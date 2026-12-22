@ai @buyer @destructive @needsModelserveOverlay @assistant_guard
Feature: The shopping assistant classifies each reply and guards high-risk answers with a judge (change eval-inline-guard)
  team-ai runs with compose/assistant-guard.override.yaml on top of llm-fake.override.yaml: the replier and
  the judge (router role judge, model guard-judge) are llm-fake. The judge verdict of each call is scripted
  by a directive in the question; traces are read from the fake's Langfuse ingestion. Buyers go through the
  gateway. Serial lane: team-ai is recreated with other guard settings and restored when the run ends.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings
    And a buyer exists

  Scenario: A passing hold reply is returned unchanged
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests
    And the trace metadata "guard_verdict" equals "pass"

  Scenario: Two failures return the fixed safe answer
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "cod"
    And the replier was called exactly 2 times
    And the trace of the reply carries tag "guard_fail"
