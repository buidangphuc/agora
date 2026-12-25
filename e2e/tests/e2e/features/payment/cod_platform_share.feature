@order
Feature: The platform pays its share of a cash-on-delivery order
  The seller collects cash, and the platform pays what xu and a platform voucher took off the price.
  (change cod-platform-share)

  Scenario: CPS-16 A cash-on-delivery sale and its return move the share end to end
    Given a buyer "bo" with 200000 xu
    And shops "cash", "spare" and "third" that each sell an item of 100000 dong
    When "bo" buys the item of "cash" for cash on delivery with 40000 xu
    And the shop "cash" ships and completes the order
    Then the shop "cash" has a balance of 40000
    When "bo" returns 50000 of the order of "cash" and the shop says it paid outside the system
    Then the xu of that return are back with "bo" and off the balance of "cash"
