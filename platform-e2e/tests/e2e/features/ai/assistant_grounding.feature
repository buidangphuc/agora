@ai @buyer @needsModelserveOverlay
Feature: Shopping assistant grounded in live catalog search
  The assistant builds its product cards from team-search hits hydrated with team-domain listings, so a
  card exists only for a published in-stock listing and carries the domain's title and price. Everything
  goes through the gateway (Connect JSON). Needs team-ai with ASSISTANT_BACKEND=mock, team-search and
  team-domain (change ai-assistant-grounding). The destructive scenarios stop team-search or recreate
  team-ai with compose/rag-off.override.yaml and restore the standing stack in teardown.

  Scenario: A published in-stock listing becomes a card
    When a seller publishes a listing with stock 5 and a buyer asks the assistant for its unique title
    Then the response has a product card whose listing id, title and price equal that listing's domain values
    Given the assistant returns a published in-stock control listing
    And a published listing with stock 0 shares the control listing's title word
    When a buyer asks the assistant for that title word
    Then the response contains no product card for the listing with stock 0 and still has the control card

  @destructive
  Scenario: Search is down and no invented catalog remains
    Given the assistant returns a published in-stock control listing
    And team-search is stopped
    When a buyer asks the assistant for that title word
    Then the call succeeds with the retrieval-failed reply, no product cards and the model version "mock:assistant-v1"
    And the control card comes back once team-search is restored
