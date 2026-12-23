@buyer
Feature: Disputes are tied to a real order and its parties, and shop replies to the listing owner
  CreateDispute verifies the order (caller must be its buyer, defendant must be its
  seller), GetDispute is limited to the parties and admins, and an answer is a shop
  reply only when the caller owns the question's listing. Asserted through the gateway.

  @needsBuyer @needsListing @needsOrder
  Scenario: The buyer opens a dispute against the order's seller
    Given a buyer who placed an order on a seller's listing
    When the buyer of an order opens a dispute naming the order's seller
    Then the dispute is created
    And both the buyer and the seller can read it

  @needsBuyer @needsListing @needsOrder
  Scenario: A stranger cannot open a dispute on someone else's order
    Given a buyer who placed an order on a seller's listing
    And a second buyer who did not place the order
    When a buyer who did not place the order opens a dispute on it
    Then the gateway answers HTTP 404
