@engagement
Feature: Engagement state changes are published as facts
  Each favourite, follow and review state change is written to the outbox in the same transaction
  and published to engagement.events inside the standard EventEnvelope. A call that changes no
  state publishes nothing. (engagement-fact-events / engagement-facts)

  Scenario: Favouriting a listing publishes a fact
    Given a seller with 1 published listing "L1"
    And a buyer "b1"
    When "b1" adds "L1" to their favourites through the gateway
    Then one "FavoriteAdded" envelope for "b1" and "L1" appears on engagement.events
