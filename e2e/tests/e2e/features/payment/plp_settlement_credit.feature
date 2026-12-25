@fintech
Feature: A paid order credits its seller exactly once, from the order's own fact
  The seller is credited by payment's consumer of order's OrderPaidEvent on order.events
  (never by the payment RPC), once per payment, only for an order that became Paid, and the ledger
  store keeps its rows unique and sign-consistent.
  (port-payment-ledger-integrity / seller-settlement-credit)

  Scenario: Paying an order credits its seller with the paid amount
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    When "b1" pays a new order of "L"
    Then within the settle window the seller has exactly 1 ORDER_SETTLEMENT entry of 500000 with status COMPLETED
    And that entry references the payment transaction of the order
    And the seller's balance grew by 475000
    When "b1" calls the mock payment again for the same order
    Then the call reports the order already paid
    When a sentinel order of the seller is credited
    Then the seller has exactly 1 ORDER_SETTLEMENT entry of 500000
