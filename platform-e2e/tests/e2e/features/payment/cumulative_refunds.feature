@fintech
Feature: A payment is refunded in several parts, each identified by its refund id
  A payment can be refunded several times up to its amount; every refund carries a caller-chosen
  refund id that makes it idempotent; the payment reports what was refunded and by which refund;
  the order's seller can read the order's payment; payments refunded under the single-refund model
  keep their outcome after the migration.
  Refunds go through the gateway as the order's seller. The migration scenarios use a scratch
  database and a throwaway team-payment (serial lane, @destructive).
  (payment-refund-model / payment-cumulative-refunds)

  Scenario: Two partial refunds leave the payment partially refunded and then refunded
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    When the seller refunds 200000 of the payment with refund id "R1" and reason "damaged"
    Then the payment read by "b1" reads PARTIALLY_REFUNDED with a refunded amount of 200000
    When "b1" calls the mock payment again for the same order
    Then the call fails with "failed_precondition" and the message "payment has been refunded; it cannot be paid again"
    And the payment read by "b1" reads PARTIALLY_REFUNDED with a refunded amount of 200000
    When the seller refunds 300000 of the payment with refund id "R2"
    Then the payment read by "b1" reads REFUNDED with a refunded amount of 500000
    And the payment read by "b1" lists 2 refunds with source SELLER_OR_ADMIN, source ids "R1" and "R2" and requested and applied amounts of 200000 and 300000
    And the first refund of the payment read by "b1" has reason "damaged"
    And the seller's ledger shows the ORDER_SETTLEMENT referencing the payment id
    And the seller's REFUND_DEDUCTION entries are -200000 and -300000
    And each REFUND_DEDUCTION entry references the refund it deducts
    And the seller's balance is 0
