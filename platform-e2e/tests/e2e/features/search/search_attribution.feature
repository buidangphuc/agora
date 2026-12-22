@search @analytics
Feature: Search responses carry a request id and a model version that the beacons and the report use
  SearchListings and RunSavedSearch return a fresh request_id and a model_version naming the
  retrieval path that ran. The /search page passes both to its impression and click beacons and the
  admin GetSearchPerformance report groups them per model version. Scenarios are named after the
  `#### Scenario:` titles of change search-attribution (spec search-attribution). Scenarios tagged
  needsModelserveOverlay need platform-e2e/compose/modelserve.override.yaml. The ranker version
  override, the engine-less handler, the failing index, team-ai and the empty request_id page are
  unit-verified.

  Scenario: A search returns a request id
    Given a published listing whose title carries a unique keyword is searchable
    When a buyer searches for that keyword through the gateway
    Then the response request_id matches 32 lowercase hex characters
    When a caller with no principal searches for that keyword through the gateway
    Then the response carries a valid request_id and model_version

  Scenario: An admin through the gateway receives search_results rows
    Given the seeded admin for search performance
    When a visitor posts a search_results impression under a fresh model version
    Then every row of the admin's search performance report has placement_id "search_results" and the fresh model version has a row
    Given 3 listings are indexed under one keyword for the search page
    When the buyer opens the search results for that keyword recording the beacons
    And the buyer clicks the first search result
    Then the search_results impression beacons and the click beacon carry one 32 hex impression_id, one model_version and placement_id "search_results"
