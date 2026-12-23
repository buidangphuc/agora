@eval @overlay_eval_labeling @eval_judges @langfuse
Feature: Batch labels are written back to Langfuse with a pseudonym

  Scenario: EJ-07 The score appears on the trace (Human score appears on the trace)
    Given 1 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=SYNTHETIC criterion=relevance
    When "labeler-1" labels every task FAIL with critique "wrong price"
    Then within 30 seconds the trace holds a CATEGORICAL score "human_relevance" valued "fail"
    And the score carries a 16 hex character labeller pseudonym that is not the labeller id
