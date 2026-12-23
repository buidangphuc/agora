@order
Feature: ListSellerOrders pages, filters, searches and counts the seller's own orders
  Black box through the gateway. Orders are seeded by real checkouts and status updates.
  (order-seller-list-paging, initiative seller-centre)

  Scenario: Pages cover the seller's orders exactly once
    Given a seller "A" owning 250 orders
    And the request has page_size 100
    When "A" follows next_cursor until it is empty
    Then the pages hold 100, 100 and 50 orders
    And no order id repeats across the pages
    And created_at never increases across the pages
    And every page reports page.total 250
