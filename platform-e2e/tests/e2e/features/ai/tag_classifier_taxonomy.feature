@ai @seller @search
Feature: Product Tag Classifier & Taxonomy Filter Enrichment
  As a seller and buyer, AI classifies SPU and SKU-level product tags to enable precise faceted search.

  Scenario: An admin principal explores and promotes
    When an admin principal explores a batch and promotes the discovered candidate
    Then both answer 200 and the tag is promoted and canonical
