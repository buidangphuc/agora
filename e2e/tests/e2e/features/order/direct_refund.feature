@order @analytics @notification @seller @buyer @integration
Feature: A direct refund reaches the order, the figures and the buyer
  OpenSpec changes direct-refund-event and goodwill-refund. The seller app has no refund button, so the refund is made through the API.

  Scenario: Direct refund: The refund reaches the seller, the buyer and the figures
    Given a new seller with a listing "L" priced 300000
    And "b1" pays an order of 2 units of "L"
    And the seller's figures reach 600000 revenue, 2 units and 1 order
    When the seller refunds 300000 of that order directly
    Then the seller's figures reach 300000 revenue, 2 units and 1 order
    And the order carries a direct refund of 300000
    And "b1" is told once that 300000 was refunded
    And a return of the whole order is refused and one without an amount asks for the rest
