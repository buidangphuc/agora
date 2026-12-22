@search @buyer
Feature: Search dynamic facets from classified tags
  As a buyer
  I want to filter by technical specs and variant options
  So that I only see listings with a variant I could actually buy

  Scenario: Listing Events Index SPU Tags
    Given a seller publishes a listing titled with Bluetooth 5.3, ANC and 65W GaN fast charging
    When the listing event has been indexed
    Then SearchListings with the filter tag.connectivity bluetooth-5-3 returns the listing, and the same search with tag.connectivity wifi-6 does not

  Scenario: Tag Classification Is Not Reachable At The Edge
    When an anonymous caller and a signed-in buyer call ClassifyTags through the gateway
    Then both calls fail with unimplemented and no classification is returned
