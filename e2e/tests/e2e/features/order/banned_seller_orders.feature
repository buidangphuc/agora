@order @admin
Feature: A ban ends the seller's unshipped orders
  When an admin bans a seller, order cancels every order of the seller that has not been shipped and
  payment refunds the paid ones. Shipped orders and the orders of other sellers go on. A suspended
  seller keeps every order. (banned-seller-orders; e2e overlay: lifecycle sweep every 2s)

  Scenario: Seller ban: A ban ends the seller's unshipped orders and no other order
    Given a seller "sa" who owns a listing "A" with stock 10
    And a seller "sb" who owns a listing "B" with stock 10
    And a buyer "b1"
    And "b1" has the shipped order "sent" for 1 of "A"
    And "b1" has paid one checkout with the order "paid" for 2 of "A" and the order "other" for 1 of "B"
    And "b1" has the cash-on-delivery order "cash" for 1 of "A"
    And "b1" has the unpaid online order "unpaid" for 1 of "A"
    When the admin sets the seller "sa" to "banned"
    Then "b1" sees the orders "paid", "cash" and "unpaid" Cancelled because the seller is unavailable
    And the payment of the order "paid" is refunded once in full
    And "b1" has exactly 1 cancel notification for each of the orders "paid", "cash" and "unpaid"
    And "b1" still sees the order "other" Paid
    And "b1" does not see the order "sent" Cancelled
    When the admin sets the seller "sa" to "active"
    Then the listing "A" is on sale again with stock 9
    And a new cash-on-delivery order of "b1" for 1 of "A" stays Pending
    And "b1" sees the orders "paid", "cash" and "unpaid" Cancelled because the seller is unavailable

  Scenario: Seller ban: A suspended seller keeps the unshipped orders
    Given a seller "sa" who owns a listing "A" with stock 10
    And a buyer "b1"
    And "b1" has paid the order "paid" for 1 of "A"
    And "b1" has the cash-on-delivery order "cash" for 1 of "A"
    When the admin sets the seller "sa" to "suspended"
    Then the listing "A" leaves the store
    And the order "paid" stays Paid and the order "cash" stays Pending for "b1"
