@ai @buyer @destructive @needsModelserveOverlay @assistant_guard
Feature: The assistant arm comes from a Flipt variant flag and can vary the reply path (change eval-inline-guard)
  The variant flag assistant-arm is seeded in the stack's Flipt (variants control and treatment, one rule over a
  match-everything segment) and deleted in teardown; a scenario that stops Flipt restarts it. Buyers go through
  the gateway; the arm and its metadata are read from the trace in llm-fake's Langfuse ingestion.
  Serial lane: the flag is shared by every scenario.

  Background:
    Given team-ai runs with the assistant guard overlay and the default guard settings

  Scenario: The same buyer keeps the same arm
    Given the arm flag splits control and treatment 50/50
    And a buyer exists
    When the buyer calls ShoppingAssistant 20 times
    Then all 20 traces record the same arm

  Scenario: Traces never hold the raw principal id
    Given the arm flag splits control and treatment 50/50
    And a buyer exists
    When the buyer calls ShoppingAssistant 20 times
    Then none of the 20 traces contains the buyer's raw principal id

  Scenario: Arms split across buyers
    Given the arm flag splits control and treatment 50/50
    When 400 distinct buyers call ShoppingAssistant
    Then each arm receives between 35% and 65% of the traces

  Scenario: Flipt down runs control
    Given the arm flag splits control and treatment 50/50
    And Flipt is stopped
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the RPC answers with status OK and a non-empty reply
    And the trace of the reply carries tag "assistant"

  Scenario: Flipt down records control
    Given the arm flag splits control and treatment 50/50
    And Flipt is stopped
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm" equals "control"

  Scenario: Flipt down marks the arm unassigned
    Given the arm flag splits control and treatment 50/50
    And Flipt is stopped
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm_status" equals "unassigned"

  Scenario: A direct call without a principal is refused
    Given the arm flag splits control and treatment 50/50
    When ShoppingAssistant is called by direct gRPC with no forwarded principal
    Then the direct call is refused with "Unauthenticated"

  Scenario: A direct call without a principal leaves no trace
    Given the arm flag splits control and treatment 50/50
    When ShoppingAssistant is called by direct gRPC with no forwarded principal
    Then no trace is exported for the direct call

  Scenario: A client cannot choose the arm
    Given the arm flag assigns every buyer to control
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu" with the request headers "x-arm: treatment"
    Then the trace metadata "arm" equals "control"

  Scenario: A model target override reaches the model
    Given the treatment variant attachment is '{"model_target":"openai:fake-b"}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the replier model that received the call is "fake-b"

  Scenario: A model target override is recorded
    Given the treatment variant attachment is '{"model_target":"openai:fake-b"}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm_overrides" lists "model_target"

  Scenario: A prompt version override selects that prompt
    Given the treatment variant attachment is '{"prompt_version":3}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the system prompt was fetched with version 3

  Scenario: A prompt version override is recorded
    Given the treatment variant attachment is '{"prompt_version":3}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm_overrides" lists "prompt_version"

  Scenario: A guard override changes the mode
    Given the treatment variant attachment is '{"guard_config":{"price":{"mode":"flag","safe_answer":"x"}}}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "slow5"
    Then the RPC answers faster than the judge budget

  Scenario: A retrieval override bounds the cards
    Given 5 published listings share a unique title word
    And the treatment variant attachment is '{"retrieval":{"max_cards":2}}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "SHARED giá bao nhiêu"
    Then the response holds exactly 2 product cards

  Scenario: An out-of-range attachment is ignored
    Given 5 published listings share a unique title word
    And a buyer exists
    And the control cards for "SHARED giá bao nhiêu" are recorded
    And the treatment variant attachment is '{"retrieval":{"max_cards":50}}' and every buyer gets treatment
    When the buyer asks "SHARED giá bao nhiêu"
    Then the response cards equal the recorded control cards

  Scenario: An out-of-range attachment does not fail the RPC
    Given the treatment variant attachment is '{"retrieval":{"max_cards":50}}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the RPC answers with status OK and a non-empty reply
    And the trace of the reply carries tag "assistant"

  Scenario: An out-of-range attachment is marked unassigned
    Given the treatment variant attachment is '{"retrieval":{"max_cards":50}}' and every buyer gets treatment
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm_status" equals "unassigned"

  Scenario: A control arm sends no overrides
    Given the arm flag assigns every buyer to control
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu"
    Then the trace metadata "arm_overrides" is empty

  Scenario: A control arm uses control values
    Given the arm flag assigns every buyer to control
    And a buyer exists
    When the buyer asks "LISTING giá bao nhiêu" and the judge script is "pass"
    Then the control prompt, model, guard config and retrieval apply
