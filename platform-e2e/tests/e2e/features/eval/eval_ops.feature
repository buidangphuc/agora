@eval @eval_ops
Feature: team-eval operations, metrics and the dashboard read contract

  Scenario: EO-05 Metrics reflect activity (Metrics reflect activity)
    Given 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=3 audience=SYNTHETIC
    And the blind batch label counter is noted
    When "labeler-1" calls NextTask
    And "labeler-1" submits PASS for the current task
    Then within 30 seconds the blind batch label counter has increased by 1

  Scenario: EO-06 Metrics hold no personal data (Metrics hold no ids)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    And 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=3 audience=SYNTHETIC
    When "labeler-1" calls NextTask
    And "labeler-1" submits PASS for the current task
    And "buyer-1" sends helpful=true for reply 1
    Then the scraped metrics contain no labeller id, user id, HMAC user id, trace id or request id

  Scenario: EO-25 A rejected run does not change metrics (Rejected run leaves metrics unchanged)
    When "teamai-1" records run "r1" commit "abc123" suite "l1" with feature "price" passed 18 of 20 and tolerated rate 0.1
    Then the metric eval_l1_pass_rate for feature "price" is 0.9
    When "teamai-1" records run "r2" commit "abc123" suite "l1" with feature "price" passed 30 of 20 and tolerated rate 0.1
    Then the call fails with INVALID_ARGUMENT
    When "adminonly-1" records run "r3" commit "abc123" suite "l1" with feature "price" passed 1 of 20 and tolerated rate 0.1
    Then the call fails with PERMISSION_DENIED
    And the metric eval_l1_pass_rate for feature "price" is 0.9
    And exactly one run row exists and it holds 18 passed of 20

  Scenario: EO-16 The service starts after migration (Service starts after migration)
    Then the health endpoint reports serving
    And eval_db holds the migrated tables

  @destructive
  Scenario: EO-20 The migrations create the contract (Migrations create the dashboard read contract)
    Given the eval database is recreated empty and the migrations are run
    Then schema eval_dash holds exactly the views l1_pass_rate, judge_pass_rate, judge_human_agreement, labeler_reliability and ab_arm_metrics
    And role eval_ro exists
    When the migrations are run again
    Then the migration succeeds and the views are unchanged

  Scenario: EO-07 The read-only role cannot read base tables (Read-only role cannot read base tables)
    Then role eval_ro is denied SELECT on eval_labels, eval_items, eval_tasks and eval_review_items
    And role eval_ro can SELECT from each of the five eval_dash views

  Scenario: EO-19 The read-only role cannot write (Read-only role cannot write)
    Given 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    Then role eval_ro cannot INSERT, UPDATE, DELETE, TRUNCATE or CREATE TABLE and no row changes

  Scenario: EO-21 The reliability view exposes the pseudonym only (Reliability view holds pseudonyms only)
    Given 20 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 10 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC features=price gold=0.5
    And "labeler-1" answers every gold task correctly except 0 in the queue
    And "labeler-2" answers every gold task correctly except 5 in the queue
    Then the reliability view shows the pseudonym of "labeler-1" and no identity user id
    When UserErased arrives for "labeler-1"
    Then within 60 seconds the reliability view no longer holds the pseudonym of "labeler-1" and shows "erased"
    When UserErased arrives for "labeler-2"
    Then within 60 seconds the reliability view holds two separate erased rows with their own figures

  @destructive
  Scenario: EO-23 The read-only role logs in with the configured password (Read-only role logs in with configured password)
    Then role eval_ro logs in with "eval_ro_local" and is rejected with "wrong-password"
    When the migrations are run with EVAL_RO_PASSWORD "s3cret"
    Then role eval_ro logs in with "s3cret" and is rejected with "eval_ro_local"

  Scenario: EO-24 The arm view carries exactly the pinned columns (Arm view carries guardrails)
    Given consenting buyers "buyer-1" and "buyer-2" own 100 real replies in arm "A" with latencies 1 to 100 ms, 5 guard errors and token cost 0.002
    And the export holds for arm "A" 100 impressions, 20 card clicks and 10 add-to-carts
    Then the arm view column list is exactly arm, day, replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost
    And within 180 seconds the arm view row of "A" holds 100, 0.2, 0.1, 0.05, 95 and 0.002

  Scenario: EO-26 The other views carry exactly the pinned columns (Other views carry the pinned columns)
    Then the view columns equal the pinned lists with ts as timestamptz

  Scenario: EO-22 The views reflect stored data (Dashboard views reflect data)
    Given traces judged by "relevance" with human verdicts are snapshotted:
      | judge | human | count |
      | fail  | fail  | 2     |
      | pass  | pass  | 2     |
    And "admin-root" creates batch "b1" with size=4 audience=SYNTHETIC
    And "labeler-1" labels every task with the intended human verdict
    And "teamai-1" records run "r1" commit "abc123" suite "l1" with feature "price" passed 18 of 20 and tolerated rate 0.1
    And consenting buyers "buyer-1" and "buyer-2" own 100 replies in arm "A" and 0 replies in arm "B"
    And the export holds for arm "A" 100 impressions, 20 card clicks and 0 add-to-carts
    Then within 180 seconds the dashboard views reflect the stored data
