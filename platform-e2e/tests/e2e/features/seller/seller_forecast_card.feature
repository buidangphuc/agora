@seller
Feature: Seller analytics shows a demand forecast card
  The /seller/analytics page renders "Dự báo nhu cầu 14 ngày" for the top listings of the range, with the
  numbers taken from GetDemandForecast through the gateway, never recomputed or invented. A listing
  without a forecast key says there is not enough data, a failing store shows no numbers and leaves
  the page intact, and a seller cannot read another seller's forecast. Magic Listing beacons carry the
  team-ai request id and model version into the warehouse. (seller-forecast-card)

  Scenario: Seller with history sees the forecast
    Given a seller with a paid order line and a stored forecast of 14 days for that listing
    And the seller is logged in the browser
    When the seller loads the analytics page
    Then the forecast card lists the listing with 14 rows of p10, p50 and p90 exactly as served
    And the forecast card shows the reorder point of the served forecast rounded up
    And the forecast card shows the served model version and the run date as dd/mm/yyyy

  @needsSeller
  Scenario: Provenance reaches the warehouse
    Given a seeded seller is logged in
    When the seller opens the new listing form for Magic Listing
    And the seller generates a Magic Listing draft
    Then the warehouse holds an ai_interaction event of that seller whose model_version is the one team-ai serves and whose impression_id is not empty
