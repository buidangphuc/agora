Feature: The model input carries a system prompt and bounded session history, and personal data is redacted
  What the model receives is read from the fake provider's record of each request. Calls go
  through the gateway with Connect streaming on ChatService/StreamChat; the assistant log
  scenario uses ShoppingAssistant. Change: ai-path-resilience (llm-inference-resilience,
  requirements 6 and 7).

  Scenario: Phone and citizen ID are masked before the model
    Given a freshly registered buyer for the LLM checks
    When the buyer streams "gọi 0912 345 678, CCCD 079123456789"
    Then the request the fake provider received contains redaction markers and neither "0912 345 678" nor "079123456789"

  Scenario: Assistant logs carry redacted text
    Given a freshly registered buyer for the LLM checks
    When the buyer asks the Shopping Assistant through the gateway a question containing "a.b@example.com"
    Then no team-ai log line contains "a.b@example.com"
