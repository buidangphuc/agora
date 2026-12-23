@seller
Feature: The seller app reads one bounded page at a time
  /seller/orders and /seller fetch only the displayed page, filter, search and count in the owning
  services, the ads and bundle pickers search by typing, and a failing source degrades only its own
  block. Orders and listings are seeded through the gateway; outages stop the real service.
  (seller-server-paging-ui, initiative seller-centre)

  Scenario: First page of a large shop
    Given a logged-in seller owns 5000 PENDING orders seeded in the order database
    When the seller opens the orders page
    Then the orders table shows 20 rows
    And the "Tất cả" badge shows 5000
    And the seller app issued exactly one ListSellerOrders call with page_size 20
    And the seller orders dashboard displays the order status tabs
    When the seller records the orders shown
    And the seller clicks "Trang sau"
    Then the URL holds a cursor and page 2
    And the orders table shows 20 rows
    And the orders shown share no order with the recorded orders

  Scenario: Search text stays out of the server logs
    Given a logged-in seller owns 3 PENDING orders
    When the seller starts the order search "0901234567" and the browser storage is read
    Then the seller app server output since the request does not contain the search text
    And no cookie or browser storage of the seller app contains the search text
