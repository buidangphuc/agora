@order @integration
Feature: A listing's sold count is published as an absolute value
  team-order keeps a per-listing sold count (paid minus cancelled-from-PAID or refunded) in the
  same transaction as each order transition and publishes it on order.events as a
  ListingSalesChanged message keyed by listing_id (order-listing-sales). The count is observed
  black box through those messages: each message carries the absolute post-change value.

  Scenario: Payment adds the order quantity
    Given a seller with a listing "L"
    And a buyer "b1"
    When "b1" pays an order "O" of 2 of "L"
    Then the ListingSalesChanged values for "L" are exactly 2

  Scenario: Cancel from PAID subtracts the order quantity
    Given a seller with a listing "L"
    And a buyer "b1"
    And "b1" has paid an order "O1" of 3 of "L"
    And "b1" has paid an order "O2" of 2 of "L"
    When "b1" cancels the order "O2"
    Then the ListingSalesChanged values for "L" are exactly 3, 5, 3
