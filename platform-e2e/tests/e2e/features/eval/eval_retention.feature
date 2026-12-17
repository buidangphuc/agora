@eval @eval_ops @destructive @retention_override
Feature: Real-trace labels expire with the trace

  Scenario: EO-08 An expired real label is deleted (Expired real label is deleted)
    Given a real trace aged 91 days is snapshotted
    And "admin-root" creates batch "b1" with size=1 audience=REAL criterion=relevance
    And "admin-root" labels every task FAIL with critique "retention critique"
    And the human score of the trace is present in Langfuse
    When team-eval is restarted with a real label retention of 90 days
    Then within 180 seconds the label, text copy and snapshot row of the real trace are gone
    And the human score of the trace is deleted from Langfuse
