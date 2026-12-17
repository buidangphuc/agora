@eval @eval_labeling
Feature: Labeller reliability is computed from controls and exposed pseudonymously
  Gold items live in feature "general" so that the ordinary draw of a batch restricted to "price" never consumes them.

  Scenario: EC-07 Gold accuracy is computed (Gold accuracy is computed)
    Given 20 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 10 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC features=price gold=0.5
    When "labeler-1" answers every gold task correctly except 2 in the queue
    And "admin-root" lists labeller stats with page size 10
    Then the call succeeds
    And exactly 1 labeller stat is listed with gold_accuracy 0.8 and control_samples 10

  Scenario: EC-08 Self-consistency is computed (Self-consistency is computed)
    Given 50 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=50 audience=SYNTHETIC features=price repeat=0.1
    When "labeler-1" answers every repeated task equally except 1 in the queue
    And "admin-root" lists labeller stats with page size 10
    Then exactly 1 labeller stat is listed with self_consistency 0.8 and control_samples 5

  Scenario: EC-11 A labeler cannot read reliability (Labeler cannot read stats)
    When "labeler-1" lists labeller stats with page size 10
    Then the call fails with PERMISSION_DENIED

  Scenario: EC-12 A weak labeller keeps receiving tasks (A weak labeller keeps labelling)
    Given 40 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 10 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC features=price gold=0.5
    When "labeler-1" answers every gold task correctly except 5 in the queue
    And "admin-root" lists labeller stats with page size 10
    Then exactly 1 labeller stat is listed with gold_accuracy 0.5 and control_samples 10
    And the listed labeller has weight 0
    When "admin-root" creates batch "b2" with size=5 audience=SYNTHETIC features=price
    And "labeler-1" calls NextTask
    Then the call succeeds
    And the response carries a task
    When "labeler-1" submits PASS for the current task
    Then the call succeeds

  Scenario: EC-23 Stats page and expose only the pinned fields (Stats page and hide identity)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 5 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=10 audience=SYNTHETIC features=price gold=0.5
    And "labeler-1" answers every gold task correctly except 0 in the queue
    And "labeler-2" answers every gold task correctly except 0 in the queue
    And "labeler-3" answers every gold task correctly except 0 in the queue
    When "admin-root" lists labeller stats with page size 2
    Then the stats page holds 2 stats and a next page token
    When "admin-root" lists the next labeller stats page with page size 2
    Then the stats page holds 1 stats and no next page token
    And every listed stat has exactly the six pinned fields and no identity
    When "admin-root" lists labeller stats with page size 101
    Then the call fails with INVALID_ARGUMENT
