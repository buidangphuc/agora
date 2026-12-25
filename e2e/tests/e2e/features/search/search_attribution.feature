@search @analytics
Feature: Search responses carry a request id and a model version that the beacons use
  SearchListings and RunSavedSearch return a fresh request_id and a model_version naming the
  retrieval path that ran. The /search page passes both to its impression and click beacons, and the
  click beacon leaves while the page navigates away. (spec search-attribution)

  Scenario: Impression and click carry the identity
    Given 3 listings are indexed under one keyword for the search page
    When the buyer opens the search results for that keyword recording the beacons
    And the buyer clicks the first search result
    Then the search_results impression beacons and the click beacon carry one 32 hex impression_id, one model_version and placement_id "search_results"
