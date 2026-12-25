@seller
Feature: Magic Listing beacons keep the provenance of the draft
  Magic Listing beacons carry the ai request id and model version into the warehouse.
  (seller-forecast-card)

  @needsSeller
  Scenario: Provenance reaches the warehouse
    Given a seeded seller is logged in
    When the seller opens the new listing form for Magic Listing
    And the seller generates a Magic Listing draft
    Then the warehouse holds an ai_interaction event of that seller whose model_version is the one ai serves and whose impression_id is not empty
