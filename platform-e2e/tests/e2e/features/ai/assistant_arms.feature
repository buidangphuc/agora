@ai @buyer @destructive @needsModelserveOverlay @assistant_guard
Feature: The assistant arm comes from a Flipt variant flag and can vary the reply path (change eval-inline-guard)
  The variant flag assistant-arm is seeded in the stack's Flipt (variants control and treatment, one rule over a
  match-everything segment) and deleted in teardown; a scenario that stops Flipt restarts it. Buyers go through
  the gateway; the arm and its metadata are read from the trace in llm-fake's Langfuse ingestion.
  Serial lane: the flag is shared by every scenario.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings

  Scenario: Flipt down runs control
    Given the arm flag splits control and treatment 50/50
    And Flipt is stopped
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the RPC answers with status OK and a non-empty reply
    And the trace of the reply carries tag "assistant"
    And the trace metadata "arm" equals "control"
    And the trace metadata "arm_status" equals "unassigned"

  Scenario: A model target override reaches the model
    Given the treatment variant attachment is '{"model_target":"openai:fake-b"}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the replier model that received the call is "fake-b"
    And the trace metadata "arm_overrides" lists "model_target"
