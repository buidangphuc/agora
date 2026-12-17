@eval @eval_ops
Feature: L1 run summaries are stored from service-team-ai only

  Scenario: EO-01 A run summary is stored (A run summary is stored)
    When "teamai-1" records run "r1" commit "abc123" suite "l1" with feature "price" passed 18 of 20 and tolerated rate 0.1
    Then the call succeeds
    And the run history view shows 18 passed of 20 for feature "price"
    And the metric eval_l1_pass_rate for feature "price" is 0.9

  Scenario: EO-02 A repeated run id does not duplicate (Repeated run id does not duplicate)
    When "teamai-1" records run "r1" commit "abc123" suite "l1" with feature "price" passed 18 of 20 and tolerated rate 0.1
    And "teamai-1" records run "r1" commit "abc123" suite "l1" with feature "price" passed 5 of 10 and tolerated rate 0.1
    Then the call succeeds
    And exactly one run row exists and it holds 5 passed of 10

  Scenario Outline: EO-03 Impossible counts are rejected (Impossible counts are rejected)
    When "teamai-1" records run "<run>" commit "<commit>" suite "l1" with feature "<feature>" passed <passed> of <total> and tolerated rate <rate>
    Then the call fails with INVALID_ARGUMENT
    And no run row exists

    Examples:
      | run | commit | feature | passed | total | rate |
      | r1  | abc123 | price   | 21     | 20    | 0.1  |
      | r1  | abc123 | price   | -1     | 20    | 0.1  |
      | r1  | abc123 | price   | 5      | -20   | 0.1  |
      | r1  | abc123 | price   | 5      | 20    | 1.5  |
      | r1  | abc123 | price   | 5      | 20    | -0.1 |
      |     | abc123 | price   | 5      | 20    | 0.1  |
      | r1  |        | price   | 5      | 20    | 0.1  |
      | r1  | abc123 |         | 5      | 20    | 0.1  |

  Scenario Outline: EO-04 Only service-team-ai records runs (Only service-team-ai records runs)
    When "<who>" records run "r1" commit "abc123" suite "l1" with feature "price" passed 18 of 20 and tolerated rate 0.1
    Then the call fails with PERMISSION_DENIED
    And no run row exists

    Examples:
      | who         |
      | buyer-1     |
      | labeler-1   |
      | adminonly-1 |
      | admin-root  |
