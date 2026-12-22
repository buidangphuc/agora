@order
Feature: Order status changes follow one transition table and are compare-and-set
  Which status changes are legal and who may make them, how team-order enforces them atomically
  under concurrency, what a cancel does to stock and vouchers, and how late payments are handled.
  (port-order-inventory-correctness / order-lifecycle-guards)

  Scenario: The seller ships a paid order
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Paid order for 2 of "L"
    When "sa" calls UpdateOrderStatus to Shipped on the order
    Then the call succeeds
    And the order read by "b1" is Shipped

  Scenario: Concurrent cancels restore stock once
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    When "b1" sends two simultaneous cancels of the order
    Then exactly one call succeeds and the other fails with failed_precondition
    And the stock of "L" is back to 10

  Scenario: Cancelling a paid order restores its stock once
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Paid order for 2 of "L"
    When "b1" cancels the order
    Then the call succeeds
    And the order read by "b1" is Cancelled
    And the stock of "L" is back to 10

  # @destructive: stops team-domain (docker stop) and relies on the short-TTL overlay
  # platform-e2e/compose/order-inventory.override.yaml (RESERVATION_TTL=20s, RESERVATION_SWEEP_INTERVAL=2s)
  # so the sweep returns the parked release within TTL + 2 sweep intervals. Serial lane only.
  @destructive
  Scenario: A cancel whose stock release fails is retried until the stock returns
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    And team-domain is stopped
    When "b1" cancels the order
    And team-domain is started again
    Then the call succeeds
    And the order read by "b1" is Cancelled
    And the stock of "L" is back to 10 within the reservation TTL and two sweep intervals

  Scenario: A late payment after cancel is ignored
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    When "b1" starts an online payment for the order
    And "b1" cancels the order
    And a late payment by "b1" is refused as cancelled
    Then the order read by "b1" stays Cancelled after the payment settles
    And the stock of "L" is back to 10

  Scenario: Payment racing cancel ends cancelled with stock restored once
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    When "b1" starts an online payment for the order
    And the payment of "b1" succeeds while "b1" cancels the order
    Then the order read by "b1" ends Cancelled
    And the stock of "L" is back to 10
