@eval @eval_labeling
Feature: The labelling task view is blind and labelers reach synthetic traces only

  Scenario: EL-01 The response carries only the blind fields (The task view is blind)
    Given 1 synthetic trace with judge relevance "fail", arm "B", model "model-zz9" and tag guard_fail is snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=SYNTHETIC
    When "labeler-1" calls NextTask
    Then the call succeeds
    And the NextTask response has exactly the fields task and remaining
    And the task has exactly the fields taskId, question, answer, cards and context
    And every card has exactly the fields title, price, currency and imageUrl
    And the serialized response contains none of "guard_fail", "arm:B", "model-zz9" and the trace id

  Scenario: EL-02 Controls look like ordinary tasks (Controls look like ordinary tasks)
    Given 24 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 6 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=SYNTHETIC features=price gold=0.1 repeat=0.1 double=0.1
    When "labeler-1" drains every task of the queue as "q"
    Then the drained queue "q" contains a gold task, a repeated task and ordinary tasks
    And all drained responses have identical field sets
    And all drained task ids are random UUIDs without a shared prefix

  Scenario: EL-09 An unauthenticated call is denied (Unauthenticated call is denied)
    When "nobody" calls NextTask without a principal
    Then the call fails with UNAUTHENTICATED
    And the failed response holds no task fields

  Scenario: EL-03 Error responses leak no source (Errors leak nothing)
    Given 3 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=3 audience=SYNTHETIC
    When "labeler-1" submits PASS for an unknown task id
    Then the call fails with NOT_FOUND
    And the error message equals "task not found"

  Scenario: EL-04 A labeler queue never holds a real trace (A labeler never gets a real trace)
    Given 50 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 50 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=100 audience=BOTH
    When "labeler-1" drains every task of the queue as "q"
    Then the drained queue "q" holds 50 distinct items
    And every task of the drained queue "q" maps to a synthetic trace

  Scenario: EL-05 A real task id is not found for a labeler (A real task id is not found)
    Given 5 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=5 audience=REAL
    When "admin-root" calls NextTask
    And "labeler-1" submits PASS for the task of "admin-root"
    Then the call fails with NOT_FOUND
    And no label is stored

  Scenario: EL-06 A real-only batch is empty for a labeler (Real-only batch is empty for labelers)
    Given 5 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=5 audience=REAL
    When "labeler-1" calls NextTask
    Then the response carries no task and remaining 0

  Scenario: EL-07 Admins receive real and synthetic items (Admins get real and synthetic)
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 10 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=20 audience=BOTH
    When "admin-root" drains every task of the queue as "q"
    Then the drained queue "q" holds both real and synthetic items

  Scenario: EL-10 An audience-both batch is synthetic-only for a labeler (Both-audience batch is synthetic-only for labelers)
    Given 50 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 50 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=100 audience=BOTH
    When "labeler-1" drains every task of the queue as "labelled"
    And "admin-root" drains every task of the queue as "admin"
    Then the drained queue "labelled" holds 50 distinct items
    And every task of the drained queue "labelled" maps to a synthetic trace
    And the drained queue "admin" holds 50 real items
