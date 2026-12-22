@search @buyer @hybrid
Feature: Multi-strategy Hybrid Retrieval Platform
  As a buyer
  I want search queries to retrieve products using both lexical keyword matching and semantic nearest neighbors
  So that I get relevant products even when terms differ or are phrasing variations

  Scenarios here are named after the `#### Scenario:` titles of change add-hybrid-retrieval-platform
  (spec search-retrieval). Those tagged @needsModelserveOverlay need
  platform-e2e/compose/modelserve.override.yaml (team-search -> modelserve router -> TEI fake).
  The RRF arithmetic, k and the weights are not observable through the gateway; those scenarios are
  exempt with a VERIFIED BY line in the delta spec (see design.md, "E2E verification").

  @needsBuyer @needsListing
  Scenario: Buyer searches catalog with multi-strategy hybrid retrieval
    Given a buyer is logged in
    When the buyer searches for "sneakers"
    Then the search results page displays matching products

  @destructive @needsModelserveOverlay
  Scenario: Model server unavailability fails open
    Given a published listing with a unique keyword is embedded and searchable
    And the modelserve router is stopped
    When a buyer searches for that keyword in SEARCH_MODE_HYBRID through the gateway
    Then the search answers 200 with the listing among the hits

  @needsModelserveOverlay
  Scenario: Search within fusion window executes multi-strategy fusion
    Given an embedded listing matching a keyword lexically and an embedded listing matching its alias only semantically
    When a buyer searches for the keyword and the alias in SEARCH_MODE_HYBRID, first page
    Then both listings are among the hits although a lexical search finds only the first one
    And the TEI fake received an embedding request for that query
    And the lexical hit of the keyword listing has a positive score
    And a semantic search for the alias ranks the semantic-only listing first
    And the TEI fake received a rerank request listing both listings
