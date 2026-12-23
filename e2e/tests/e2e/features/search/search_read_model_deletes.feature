@search @buyer
Feature: Search read-model deletes
  As a buyer
  I want a deleted listing to stay out of every search read path
  So that I never open a listing the seller removed

  Scenario: A deleted listing leaves search results, totals and facets
    Given a seller with two published listings that a seller_id search counts as total 2 and a sellers facet of 2
    When the seller deletes one of them through the gateway
    Then within 30 seconds the same search returns total 1, only the remaining listing and a sellers facet of 1, and a saved search with that filter run by a buyer returns only the remaining listing
