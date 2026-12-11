@eval @eval_judges @langfuse
Feature: Batch labels are written back to Langfuse with a pseudonym

  Scenario: EJ-07 The score appears on the trace (Human score appears on the trace)
    Given 1 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=SYNTHETIC criterion=relevance
    When "labeler-1" labels every task FAIL with critique "wrong price"
    Then within 30 seconds the trace holds a CATEGORICAL score "human_relevance" valued "fail"
    And the score carries a 16 hex character labeller pseudonym that is not the labeller id

  @destructive
  Scenario: EJ-08 A Langfuse outage does not fail the submit (Outage delays the write-back)
    Given 1 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=SYNTHETIC criterion=relevance
    And Langfuse is stopped
    When "labeler-1" labels every task FAIL with critique "wrong price"
    And Langfuse is started again
    Then within 120 seconds the trace holds exactly one score "human_relevance"

  Scenario: EJ-09 A real trace score carries no text (Real trace score carries no text)
    Given 1 real traces for feature "price" are snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=REAL criterion=relevance
    When "admin-root" labels every task FAIL with critique "secret critique text"
    Then within 30 seconds the trace holds a CATEGORICAL score "human_relevance" valued "fail"
    And the score comment is empty
    And the critique "secret critique text" is stored only in eval_db
