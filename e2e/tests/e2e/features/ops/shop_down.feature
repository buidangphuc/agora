@ops
Feature: A checkout does not need the shop service
  While shop is stopped a buyer still opens a product and orders it (change shop-rules).

  Scenario: Shop is down: A buyer still orders
    Given a product of a shop and a signed-in buyer with an address
    When the shop service is stopped
    Then the product page shows the fallback name of the shop
    And the buyer places an order for the product
