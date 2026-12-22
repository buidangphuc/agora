@order
Feature: Shipment tracking is readable only by the order's parties
  GetShipmentTracking requires a principal and returns the shipment only to the order's buyer, its
  seller, an admin or a service with order.read; any other caller gets nothing by any lookup key.
  (listing-stock-and-tracking-integrity / order-read-access)

  Scenario: The buyer and the seller read the tracking of their order
    Given a seller "sa" who owns a listing "L" with stock 5
    And a buyer "b1"
    And "b1" has a Pending order for 1 of "L"
    And "sa" ships the order with a tracking code
    When "b1" reads the shipment tracking by order id
    And "sa" reads the shipment tracking by tracking code
    Then both reads return the shipment of the order

  Scenario: A stranger gets nothing by any lookup key
    Given a seller "sa" who owns a listing "L" with stock 5
    And a buyer "b1"
    And "b1" has a Pending order for 1 of "L"
    And "sa" ships the order with a tracking code
    And a buyer "x"
    When "x" reads the shipment tracking by order id, by shipment id and by tracking code
    Then each read fails with "permission_denied" and carries no shipment data

  Scenario: An anonymous caller is unauthenticated
    Given a seller "sa" who owns a listing "L" with stock 5
    And a buyer "b1"
    And "b1" has a Pending order for 1 of "L"
    And "sa" ships the order with a tracking code
    When an anonymous caller reads the shipment tracking by tracking code
    Then the call fails with "unauthenticated"
