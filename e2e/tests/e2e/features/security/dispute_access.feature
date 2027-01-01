@buyer
Feature: Disputes are tied to a real order and its parties, and shop replies to the listing owner
  CreateDispute verifies the order (caller must be its buyer, defendant must be its
  seller), GetDispute is limited to the parties and admins, and an answer is a shop
  reply only when the caller owns the question's listing. Asserted through the gateway.

  Scenario: A stranger cannot open a dispute on someone else's order
    Given a buyer who placed an order on a seller's listing
    And a second buyer who did not place the order
    When a buyer who did not place the order opens a dispute on it
    Then the gateway answers HTTP 404
    And the buyer still reads a dispute as allowed on that return
