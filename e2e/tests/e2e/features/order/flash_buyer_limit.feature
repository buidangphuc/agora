@order @promo
Feature: A flash sale limits the units of one buyer
  OpenSpec change flash-sale-buyer-limit.

  Scenario: Flash buyer limit: The limit holds from the cart to the cancel
    Given a seller's listing priced 500000 with stock 20
    And an active flash campaign on the listing with sale price 350000, stock cap 10 and 2 units per buyer
    And a buyer "b1" with a saved address and 3 of the listing in the cart
    When "b1" places the order
    Then the order of "b1" is refused because 2 units are allowed
    When "b1" lowers the cart to 2 units and places the order
    Then the order of "b1" has item unit price 350000
    And the next line of "b1" has the unit price 500000
    When "b1" cancels the order
    Then the next line of "b1" has the unit price 350000
