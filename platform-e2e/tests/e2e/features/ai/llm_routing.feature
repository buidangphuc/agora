Feature: The chat path routes each request and falls back only before the first chunk
  With CHAT_BACKEND=llm_router team-ai picks the model target per StreamChat request through
  the ordered chain primary, fb1, fb2. The calls go through the gateway; the fake provider
  (platform-e2e/fakes/llm_fake, compose/llm-fake.override.yaml) is told per request how each
  target should answer and records what it received. Change: ai-path-resilience
  (llm-inference-resilience, requirements 1 and 3).

  Scenario: A healthy primary serves the reply
    Given a freshly registered buyer for the LLM checks
    And the primary target is serving
    When the buyer streams a chat message with the fake provider scripted "primary=ok fb1=ok fb2=ok"
    Then the buyer receives one complete reply from "primary" and no error
    And the fake provider received requests for that message only from "primary"

  Scenario: A primary 429 before the first token falls back
    Given a freshly registered buyer for the LLM checks
    When the buyer streams a chat message with the fake provider scripted "primary=429 fb1=ok fb2=ok"
    Then the buyer receives one complete reply from "fb1" and no error
    And the fake provider did not call "fb2" for that message
