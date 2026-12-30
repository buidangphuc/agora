@shop @order
Feature: The shop on orders and in the search
  An order names the shop that sells, and a search can be narrowed to one shop (change
  shop-on-orders-search). Every account, shop and listing is made by the scenario.

  Scenario: Order shop: Two sellers give two orders
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    When "b1" places the order with the same selection
    Then there is one order per seller, each naming the shop of its seller

  Scenario: Search shop: Filter by shop
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    When a visitor searches in shop "A" only
    Then the listing of shop "A" is found and nothing of another shop is returned
