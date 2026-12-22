@order
Feature: Shipping and voucher settlement of an order stay consistent
  A shipment is written with its status change or not at all, an unpaid online order cannot be
  shipped, and a voucher hold is counted while its order is open and committed when a
  cash-on-delivery order completes.
  (order-fulfilment-integrity, promotion-quota-integrity)

  Scenario: Fulfilment: A duplicate tracking code leaves the order unshipped
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Paid order for 1 of "L"
    And "sa" ships the order with a remembered tracking code
    And a buyer "b2"
    And "b2" has a Paid order for 1 of "L"
    When "sa" calls CreateShipment for the order with the remembered tracking code
    Then the call fails
    And the order read by "b2" remains Paid
    And the shipment of the order is not readable by "b2"
    When "sa" calls CreateShipment for the order
    Then the call succeeds
    And the order read by "b2" is Shipped

  Scenario: Fulfilment: An unpaid online-pay order cannot be shipped
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has an unpaid online order for 1 of "L"
    When "sa" calls CreateShipment for the order
    Then the call fails with "failed_precondition"
    And the order read by "b1" remains Pending
    And the shipment of the order is not readable by "b1"

  Scenario: Fulfilment: UpdateOrderStatus cannot ship an unpaid online-pay order
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has an unpaid online order for 1 of "L"
    When "sa" calls UpdateOrderStatus to Shipped on the order
    Then the call fails with "failed_precondition"
    And the order read by "b1" remains Pending

  Scenario: Fulfilment: The buyer confirming a COD order commits its voucher
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And a buyer "b2"
    And a platform voucher with a quota of 1
    And "b1" has a Pending order for 1 of "L" placed with the voucher
    And the voucher is used 0 times
    When "sa" calls UpdateOrderStatus to Shipped on the order
    And "b1" confirms receipt of the order
    Then the order read by "b1" is Completed
    And the voucher ends up used 1 times
    And "b2" cannot check out 1 of "L" with the voucher

  Scenario: Live holds count toward the quota
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And a buyer "b2"
    And a platform voucher with a quota of 1
    When "b1" has a Pending order for 1 of "L" placed with the voucher
    Then the voucher is used 0 times
    And "b2" cannot check out 1 of "L" with the voucher
    When "b1" cancels the order
    Then "b2" can check out 1 of "L" with the voucher
