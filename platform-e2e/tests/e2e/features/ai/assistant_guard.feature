@ai @buyer @destructive @needsModelserveOverlay @assistant_guard
Feature: The shopping assistant classifies each reply and guards high-risk answers with a judge (change eval-inline-guard)
  team-ai runs with compose/assistant-guard.override.yaml on top of llm-fake.override.yaml: the replier and
  the judge (router role judge, model guard-judge) are llm-fake. The judge verdict of each call is scripted
  by a directive in the question; traces are read from the fake's Langfuse ingestion. Buyers go through the
  gateway. Serial lane: team-ai is recreated with other guard settings and restored when the run ends.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings
    And a buyer exists

  Scenario: A price question is classified as price
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace of the reply carries tag "feature:price"

  Scenario: A cash on delivery keyword wins over price
    When the buyer asks "LISTING ship COD giá bao nhiêu"
    Then the trace of the reply carries tag "feature:cod"

  Scenario: A cash on delivery reply carries a single feature tag
    When the buyer asks "LISTING ship COD giá bao nhiêu"
    Then the trace of the reply carries exactly 1 tag starting with "feature:"

  Scenario: No grounding match is general
    When the buyer asks "NOMATCH"
    Then the trace of the reply carries tag "feature:general"

  Scenario: Grounding failure never fails the reply
    Given team-search is stopped
    When the buyer asks "LISTING giá bao nhiêu"
    Then the RPC answers with status OK and a non-empty reply
    And the trace of the reply carries tag "assistant"

  Scenario: Grounding failure is classified general
    Given team-search is stopped
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace of the reply carries tag "feature:general"

  Scenario: Default safe answers are the pinned texts
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "price"

  Scenario: The stock default safe answer is pinned
    When the buyer asks "LISTING còn hàng không" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "stock"

  Scenario: The returns default safe answer is pinned
    When the buyer asks "LISTING có được đổi trả không" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "returns"

  Scenario: The cod default safe answer is pinned
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "cod"

  Scenario: Guard disabled bypasses the judge
    Given team-ai runs with the assistant guard overlay and the guard disabled
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+fail"
    Then the judge received 0 requests
    And the trace metadata "guard_verdict" equals "none"

  Scenario: Guard disabled returns the unguarded reply
    Given team-ai runs with the assistant guard overlay and the guard disabled
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+fail"
    Then the reply_text is the replier's reply number 1
    And the trace metadata "guard_verdict" equals "none"

  Scenario: A passing hold reply is returned unchanged
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests

  Scenario: A passing hold reply costs one judge call
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the judge received exactly 1 requests

  Scenario: A passing hold reply is recorded as pass
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the trace metadata "guard_verdict" equals "pass"

  Scenario: A failing reply is regenerated once with the critique
    When the buyer asks "LISTING giá bao nhiêu" with the judge script "fail+pass" and critique "price not in grounding"
    Then the reply_text is the replier's reply number 2

  Scenario: The regeneration input carries the critique
    When the buyer asks "LISTING giá bao nhiêu" with the judge script "fail+pass" and critique "price not in grounding"
    Then the second replier input contains "price not in grounding"

  Scenario: A regeneration calls the replier twice
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "fail+pass"
    Then the replier was called exactly 2 times

  Scenario: Two failures return the fixed safe answer
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then the reply_text equals the pinned default safe answer of "cod"

  Scenario: Two failures stop at one regeneration
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then the replier was called exactly 2 times

  Scenario: Two failures tag the trace
    When the buyer asks "LISTING ship COD được không" and the judge script is "fail+fail"
    Then the trace of the reply carries tag "guard_fail"

  Scenario: A judge timeout passes the reply
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "slow5"
    Then the RPC answers with status OK within the judge budget plus 100 ms
    And the judge received exactly 1 requests

  Scenario: A judge timeout returns the unguarded reply
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "slow5"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests

  Scenario: A judge timeout tags the trace
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "slow5"
    Then the trace of the reply carries tag "guard_error"

  Scenario: A malformed judge answer passes the reply
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "malformed"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests

  Scenario: A malformed judge answer tags the trace
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "malformed"
    Then the trace of the reply carries tag "guard_error"

  Scenario: The judge never sees a user identifier
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the request the judge received does not contain the buyer's principal id

  Scenario: A flag reply does not wait for the judge
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "slow5"
    Then the RPC answers within 50 ms of the guard-off latency
    And the judge received exactly 1 requests

  Scenario: A flag reply is the unguarded reply
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "slow5"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests

  Scenario: A flag failure only tags the trace
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then the trace of the reply carries tag "guard_fail"

  Scenario: A flag failure leaves the reply unchanged
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then the reply_text is the replier's reply number 1
    And the judge received exactly 1 requests

  Scenario: A flag failure does not regenerate
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then the replier was called exactly 1 times
    And the judge received exactly 1 requests

  Scenario: Pending checks are bounded
    Given team-ai runs with the assistant guard overlay and at most 2 pending flag checks
    And 2 grounded general questions are being judged by a slow judge
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then the judge received 0 requests

  Scenario: A skipped check is counted
    Given team-ai runs with the assistant guard overlay and at most 2 pending flag checks
    And 2 grounded general questions are being judged by a slow judge
    When the buyer asks "LISTING tư vấn giúp mình" and the judge script is "fail"
    Then eval_guard_skipped_total for feature "general" increased by 1

  Scenario: Flag latency stays within 50 ms of guard off
    When 200 grounded general-feature requests are sent with the guard on and 200 with the guard off
    Then the p95 latency with the guard on is at most the guard-off p95 plus 50 ms
    And the guard-on runs reached the judge

  Scenario: The trace output carries the card facts
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the trace output carries the reply text and the card facts of every returned card
