@order
Feature: The seller of an order with xu is paid in full
  An order that costs 0 dong is paid without a provider, and xu do not change what its seller gets.
  (change xu-settlement)

  Scenario: XUS-13 Orders paid with xu, money and both credit their sellers end to end
    Given a buyer "bo" with 200000 xu
    And shops "all-xu", "mixed" and "money" that each sell an item of 100000 dong
    When "bo" buys the item of "all-xu" and pays all of it with xu
    Then the order of "all-xu" becomes paid and asked for no payment
    When "bo" buys the item of "mixed" with 40000 xu and pays the rest online
    And "bo" buys the item of "money" with 0 xu and pays the rest online
    Then the shops "all-xu", "mixed" and "money" have the same balance above 0
    When "bo" cancels the order of "all-xu"
    Then the shop "all-xu" has a balance of 0
