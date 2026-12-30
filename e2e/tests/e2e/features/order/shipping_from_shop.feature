@order
Feature: Shipping from the province of the shop
  The fee of an order depends on the province of its shop and of the buyer, and the order pages
  name the sending province and the promised day (change shipping-from-shop). Every account, shop
  and listing is made by the scenario.

  Scenario: Two shops in two provinces cost two fees
    Given a seller in "Đà Nẵng" with shop "A" selling a listing priced 100000
    And a seller in "Hà Nội" with shop "B" selling a listing priced 100000
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    When "b1" previews the whole cart
    And "b1" places the order with the same selection
    Then the shop "A" group and order cost 20000 and are sent from "Đà Nẵng"
    And the shop "B" group and order cost 35000 and are sent from "Hà Nội"
    And the total of the preview equals the sum of the two orders

  Scenario: The order pages name the sending province and the promised day
    Given a seller in "Đà Nẵng" with shop "A" selling a listing priced 100000
    And a buyer "b1" in "Hà Nội" with 1 of each shop's listing in the cart
    When "b1" places the order with the same selection
    Then the order page of the buyer "b1" names "Đà Nẵng" and the promised day
    And the order page of the seller of shop "A" names "Đà Nẵng" and the promised day
    And the order page of a staff member with order.view names "Đà Nẵng" and the promised day
