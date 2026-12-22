@seller
Feature: Seller listing management
  As a seller, I can publish a listing so that buyers can find my product.

  @needsSeller
  Scenario: Seller creates a new listing
    Given a seeded seller is logged in
    When the seller creates a new listing
    Then a success toast confirms the save
    And a success state offers a link to the seller's listings
    And the new listing appears in the seller's listings

  Scenario: Eleventh listing on FREE shows the upgrade CTA
    Given a plan-ui FREE seller owns 10 published listings
    When the plan-ui seller submits a new listing
    Then the plan-ui form shows the cap message and an upgrade link to the plans page
    And the plan-ui seller owns 10 listings
