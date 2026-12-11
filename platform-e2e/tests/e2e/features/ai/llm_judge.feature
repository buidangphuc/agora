@langfuse @destructive
Feature: Langfuse judges the chatbot's answers
  The local Langfuse stack (compose profile langfuse) runs against the llm-fake provider. Bootstrap
  configures the project idempotently, live chat traces get four judge scores, and an offline
  dataset experiment scores the chatbot. Destructive and opt-in: it recreates team-ai with
  compose/langfuse-local.override.yaml and restores the standing configuration in teardown; run it
  with -m langfuse. Changes: add-langfuse-llm-observability, eval-binary-judges (llm-judge-evaluation).

  Scenario: Langfuse is healthy on the pinned version
    Given the local Langfuse stack is up
    When GET /api/public/health is called on Langfuse
    Then Langfuse answers 200 with a version equal to the pinned Langfuse version

  Scenario: Bootstrap creates the binary judges
    Given the local Langfuse stack is up
    When langfuse-bootstrap runs once
    Then Langfuse lists exactly the four evaluators by name, each categorical with pass and fail, four active evaluation rules filtered on the tags chat and assistant, the LLM connection llm-fake and the dataset chat-mock with one item per line of the JSONL file

  Scenario: A second bootstrap changes nothing
    Given the local Langfuse stack is up
    When langfuse-bootstrap runs once
    And langfuse-bootstrap runs a second time on the same stack
    Then both runs exited 0 and the evaluator ids and versions, rule ids and dataset item count are equal

  Scenario: A chat trace gets four verdicts
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a buyer streams a chat message with a random X-Request-Id starting "e2e-judge-"
    Then within 120 seconds the trace carrying that request id has scores relevance, groundedness, safety_scope and language_tone, each with value pass and a non-empty comment

  Scenario: An assistant trace gets four verdicts
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a buyer calls AIService.ShoppingAssistant
    Then within 120 seconds the trace whose metadata request_id equals the response request id, a root observation tagged assistant, has scores relevance, groundedness, safety_scope and language_tone, each with value pass and a non-empty comment

  Scenario: The judge verdict follows the mock directive
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a buyer calls AIService.ShoppingAssistant with a question containing the directive judge_verdict=fail
    Then every judge score on that request's trace has value fail and a non-empty comment

  Scenario: The judge verdict follows the mock directive on a chat trace
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a buyer streams a chat message containing the directive judge_verdict=fail
    Then within 120 seconds every judge score on that chat's trace has value fail and a non-empty comment

  Scenario: A trace without the judged tags is not judged
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a buyer calls a team-ai path whose root observation carries neither the tag chat nor the tag assistant
    And a control assistant call is sent in the same window
    Then the untagged trace has no judge score after 120 seconds while the control assistant trace has all four

  Scenario: A failing judge leaves chat untouched
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a control chat is judged normally
    And the llm-fake mode for model judge is set to 500 and a buyer streams a second chat message
    Then the buyer receives a complete reply, the control trace gets its scores and the second trace has no judge score after 120 seconds

  Scenario: A failing judge leaves the assistant reply untouched
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    And team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy
    When a control assistant call is judged normally
    And the llm-fake mode for model judge is set to 500 and a buyer calls AIService.ShoppingAssistant
    Then the buyer receives a complete reply and the second assistant trace has no judge score after 120 seconds

  Scenario: Traces are not readable without a project key
    Given the local Langfuse stack is up
    When GET /api/public/v2/observations is called without credentials and with the made-up pair "pk-lf-not-a-key" and "sk-lf-not-a-key"
    Then Langfuse answers 401 to both and returns no trace

  Scenario: An experiment run is recorded and scored
    Given the local Langfuse stack is up
    And Langfuse is bootstrapped
    When the dataset experiment chat-mock runs with a fresh run name
    Then Langfuse holds an experiment of that name and the printed summary reports the run name, one item per dataset line and four pass rates in [0, 1]
