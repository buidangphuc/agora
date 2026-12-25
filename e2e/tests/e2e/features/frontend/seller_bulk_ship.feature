@seller
Feature: Seller bulk ship on /seller/orders (seller-bulk-ship, initiative seller-centre)
  Scenario names equal the spec scenario titles of openspec/changes/archive/2026-11-17-seller-bulk-ship. Orders are
  seeded through the real gateway API.

  Scenario: Bulk ship: a seller ships several paid orders in the browser
    Given a bulk-ship seller has 3 shippable orders
    When the seller opens the order list
    And the seller selects all the bulk-ship orders
    And the seller types the tracking number "T1" for the first order and confirms
    Then the bulk-ship result list shows no failure reason
    And 3 of the bulk-ship orders show "Đang giao" on the order list
    And the first bulk-ship order shows the typed tracking number on its detail page
