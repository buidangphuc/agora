@eval @eval_labeling
Feature: Labelling batches are sampled at random, stratified and served as shuffled queues
  team-eval is called over gRPC with minted principals until the gateway routes exist.

  Scenario: EB-02 Same request twice draws different samples (Two identical batches differ)
    Given 60 synthetic traces for feature "price" scenario "one_match" are snapshotted
    When "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC
    And "admin-root" drains every task of the queue as "q1"
    And "admin-root" creates batch "b2" with size=20 audience=SYNTHETIC
    And "admin-root" drains every task of the queue as "q2"
    Then the drained queue "q1" holds 20 distinct items
    And the drained queue "q2" holds 20 distinct items
    And the drained queues "q1" and "q2" hold different item sets

  Scenario: EB-03 A stratum smaller than its quota is reported short (A short stratum is drawn in full)
    Given 20 synthetic traces in each stratum of features "price,stock" are snapshotted except 8 in stratum "price/no_match"
    When "admin-root" creates batch "b1" with size=160 audience=SYNTHETIC features=price,stock
    Then the batch report of "b1" shows size 148
    When "admin-root" drains every task of the queue as "q1"
    Then the drained queue "q1" holds 8 items of stratum "price/no_match"
    And the drained queue "q1" holds 20 items of stratum "stock/one_match"

  Scenario Outline: EB-04 Invalid batch parameters are rejected (Invalid batch parameters are rejected)
    When "admin-root" tries to create a batch with <args>
    Then the call fails with INVALID_ARGUMENT
    And no batch row exists

    Examples:
      | args                              |
      | size=0                            |
      | size=501                          |
      | size=10 gold=0.6                  |
      | size=10 repeat=0.51               |
      | size=10 double=-0.1               |
      | size=10 audience=AUDIENCE_UNSPECIFIED |
      | size=10 audience=99               |
      | size=10 criterion=               |
      | size=10 criterion=tone            |
      | size=10 features=pricing          |

  Scenario: EB-17 Boundary batch parameters are accepted (Boundary batch parameters are accepted)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    When "admin-root" creates batch "min" with size=1 gold=0.5 repeat=0.5 double=0.5
    And "admin-root" creates batch "max" with size=500 gold=0.5 repeat=0.5 double=0.5
    Then the stored batch "min" holds size 1 and ratios 0.5 0.5 0.5
    And the stored batch "max" holds size 500 and ratios 0.5 0.5 0.5

  Scenario Outline: EB-05 Only an admin can create a batch or set control ratios (Only an admin creates batches and sets ratios)
    When "<who>" tries to create a batch with size=10 gold=<ratio> repeat=<ratio> double=<ratio>
    Then the call fails with PERMISSION_DENIED
    And no batch row exists

    Examples:
      | who       | ratio |
      | labeler-1 | 0     |
      | labeler-1 | 0.1   |
      | buyer-1   | 0     |
      | buyer-1   | 0.1   |

  @destructive @langfuse
  Scenario: EB-06 Langfuse unavailable fails the build (Langfuse outage fails batch creation)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And Langfuse is stopped
    When "admin-root" tries to create a batch with size=10
    Then the call fails with UNAVAILABLE
    And no batch row exists
    And no item text is stored

  Scenario: EB-21 GetBatchReport needs eval.admin and a known batch (Batch report authz and unknown batch)
    When "labeler-1" asks for the report of an unknown batch
    Then the call fails with PERMISSION_DENIED
    When "admin-root" asks for the report of an unknown batch
    Then the call fails with NOT_FOUND

  Scenario: EB-07 Two labellers see different orders (Queues are shuffled per labeller)
    Given 20 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC
    When "labeler-1" drains every task of the queue as "first"
    And "labeler-2" drains every task of the queue as "second"
    Then the drained queue "first" holds 20 distinct items
    And the drained queue "second" holds 20 distinct items
    And the drained queues "first" and "second" hold the same items in a different order

  Scenario: EB-08 NextTask returns the same task until it is answered (NextTask is stable until answered)
    Given 5 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=5 audience=SYNTHETIC
    When "labeler-1" calls NextTask
    And "labeler-1" calls NextTask again
    Then both NextTask responses carry the same task id

  Scenario: EB-09 An exhausted queue returns no task (Exhausted queue returns no task)
    Given 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=3 audience=SYNTHETIC
    And "labeler-1" drains every task of the queue as "q1"
    When "labeler-1" calls NextTask
    Then the response carries no task and remaining 0

  Scenario: EB-18 Remaining counts down (Remaining counts down)
    Given 20 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC
    When "labeler-1" calls NextTask
    Then the response reports remaining 20
    When "labeler-1" submits PASS for the current task
    And "labeler-1" calls NextTask
    Then the response reports remaining 19

  Scenario: EB-10 NextTask without scope is denied (NextTask requires eval.label)
    Given 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=3 audience=SYNTHETIC
    When "noscope-1" calls NextTask
    Then the call fails with PERMISSION_DENIED

  Scenario: EB-25 The oldest batch drains first (Oldest batch drains first)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 6 synthetic traces for feature "stock" scenario "one_match" are snapshotted
    And "admin-root" creates batch "a" with size=10 audience=SYNTHETIC features=price
    And "admin-root" creates batch "b" with size=6 audience=SYNTHETIC features=stock
    When "labeler-1" drains every task of the queue as "q"
    Then the drained queue "q" served 10 items of feature "price" followed by 6 items of feature "stock"
    And the drained queue "q" reported remaining 10 down to 1 and then 6 down to 1
    When "labeler-1" calls NextTask
    Then the response carries no task and remaining 0

  Scenario: EB-30 An erasure committed during the fetch leaves no item (A batch never stores an erased user's items)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 5 real traces for feature "price" are snapshotted
    And the owner of the real traces is erased after the snapshot
    When "admin-root" creates batch "b1" with size=15 audience=BOTH features=price
    Then the batch report of "b1" shows size 10
    When "admin-root" drains every task of the queue as "q1"
    Then the drained queue "q1" holds 10 distinct items
