@ai @eval @eval_synthetic @langfuse @destructive
Feature: Synthetic assistant traffic is generated, tagged and kept apart from buyers (change eval-l1-synthetic)
  The generator fills 20 Langfuse datasets through llm-fake. The experiment runner calls ShoppingAssistant
  by direct gRPC as service-eval-synth and the resulting Langfuse traces carry the synthetic tag. Needs the
  langfuse profile, compose/langfuse-local.override.yaml on team-ai and the fake judge healthy.

  Scenario: generator_fills_datasets - a full generator run fills every feature and scenario cell
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    When the case generator runs with its defaults
    Then the generator exits with code 0
    And 20 datasets one per feature and scenario cell exist
    And every dataset holds between 45 and 50 items
    And every generated item has metadata source "synthetic" and no expected output

  Scenario: experiment_traces_tagged_synthetic - experiment traces carry the synthetic and cell tags
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse for synthetic traffic
    And dataset "assistant-price-one_match" is filled by the generator
    And a hand-written gold item with expected verdict "fail" exists in dataset "assistant-price-one_match"
    When the assistant experiment runs over "assistant-price-one_match"
    Then the experiment exits with code 0
    And the experiment summary reports items equal to the dataset size
    And every trace of the run has the tags "assistant", "synthetic", "feature:price" and "scenario:one_match"
    And exactly the gold item traces carry metadata gold_verdict and it equals the expected verdict

  Scenario: buyer_request_not_synthetic - a buyer asking the same question is not tagged synthetic
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse for synthetic traffic
    When a buyer asks the assistant a question through the gateway
    Then the Langfuse trace of the reply has the tag "assistant"
    And the Langfuse trace of the reply does not have the tag "synthetic"
