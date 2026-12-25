@ai @seller
Feature: AI magic listing
  As a seller, the AI copilot drafts my listing so I publish faster.

  @needsSeller
  Scenario: AI fills the listing description
    Given a seeded seller is logged in
    When the seller opens the new listing form
    And the seller clicks the AI generate button
    And the seller applies all AI suggestions
    Then the description field is filled by AI

  @needsSeller
  Scenario: The price comes from similar listings of other sellers
    Given three other sellers have two similar listings each
    And a seeded seller is logged in
    When the seller opens the new listing form
    And the seller asks AI for a suggestion for the same product
    Then the suggested price lies inside their prices and names 6 similar products

  @needsSeller
  Scenario: Without similar products the form shows no price
    Given a seeded seller is logged in
    When the seller opens the new listing form
    And the seller asks AI for a suggestion for a product nobody sells
    Then the form says that there are too few similar products
