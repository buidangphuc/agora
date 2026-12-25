@order
Feature: A refund gives money back as money and xu as xu
  Every refund returns both parts of an order in the proportion used.
  (change xu-refunds)

  Scenario: XUR-16 Returns and a cancel give xu and money back end to end
    Given a buyer "bo" with 300000 xu
    And shops "mixed", "all-xu" and "money" that each sell an item of 100000 dong
    When "bo" buys the item of "mixed" with 40000 xu and pays the rest online
    And the shop "mixed" refunds a return of 50000 for "bo"
    Then the payment of "mixed" has 50000 back in money and xu, and "bo" has these xu
    When the shop "mixed" refunds a return of the rest for "bo"
    Then the payment of "mixed" is refunded in full, and "bo" has 300000 xu
    When "bo" buys the item of "all-xu" and pays all of it with xu
    Then the order of "all-xu" becomes paid and asked for no payment
    When "bo" cancels the order of "all-xu"
    Then "bo" is left with 300000 xu
    And the shop "mixed" has a balance of 0
    And the shop "all-xu" has a balance of 0
