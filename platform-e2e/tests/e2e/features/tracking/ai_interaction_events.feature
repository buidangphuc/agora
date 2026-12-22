@tracking @ai
Feature: AI surfaces report shown, accepted and edited as ai_interaction beacons with no free text
  The shopping assistant, the seller chat copilot, Magic Listing and the PDP review summary each send
  `ai_interaction` beacons (surface, action and at most a listing id) through the tracking queue to the
  gateway. team-ai runs in its default mock mode, never a real LLM (frontend-ai-interaction-events).
  Scenario names equal the spec scenario titles; the beacons are captured in the browser.

  # ── Shopping assistant ────────────────────────────────────────────────

  @needsBuyer
  Scenario: The shown event carries the reply provenance in wire fields only
    Given a buyer is logged in
    And the browser records AI beacons
    And the browser records assistant replies
    When the buyer asks the assistant for a product and a product card is shown
    Then exactly 1 "assistant" "shown" AI events are captured
    And every captured "assistant" "shown" AI event carries an impressionId equal to the reply request id
    And every captured "assistant" "shown" AI event carries a non-empty modelVersion
    And no captured "assistant" AI event has impressionId or modelVersion in its properties

  # ── Seller chat copilot ───────────────────────────────────────────────

  @needsBuyer
  Scenario: AI events are accepted by the collector and carry no free text
    Given a buyer is logged in
    And the browser records AI beacons
    When the buyer asks the assistant "SECRET-PROMPT-7" and a product card is shown
    Then at least 1 "assistant" "shown" AI events are captured
    And every /api/track batch holding an ai_interaction beacon was answered 2xx by the gateway
    And no captured beacon body contains "SECRET-PROMPT-7" or the assistant reply text
    And every captured AI event has exactly the keys surface and action in its properties
