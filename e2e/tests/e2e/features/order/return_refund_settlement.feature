@order
Feature: An approved RMA return refunds the buyer exactly once
  order records a refunded return as one ReturnRefunded fact in the same transaction, and
  payment applies it once to the order's payment and the seller's ledger. A return can never
  take back more than the order and the payment still allow.
  (payment-refund-model / return-refund-settlement)
  Written from the spec ahead of the code (red-first). The scenarios that stop payment,
  replay Kafka records or dead-letter a fact are @destructive: serial lane only.

  Scenario: An RMA refund refunds the buyer and deducts the seller
    Given a seller with a listing whose order pays 500000
    And "b1" has paid an order of the listing and the seller is credited
    And "b1" requests the return "R1" of 200000
    When the seller approves the return "R1"
    And the seller moves the return "R1" to REFUNDED
    Then within the settle window the payment read by "b1" is PARTIALLY_REFUNDED with 200000 refunded
    And the payment lists 1 RETURN refund whose source id is the return "R1"
    And within the settle window the seller has exactly 1 REFUND_DEDUCTION of -200000 referencing the return "R1"

  # @destructive: stops payment. Serial lane only.
  @destructive
  Scenario: An RMA refund while payment is stopped is applied when it restarts
    Given a seller with a listing whose order pays 500000
    And "b1" has paid an order of the listing and the seller is credited
    And "b1" requests the return "R1" of 200000
    And the seller approves the return "R1"
    When payment is stopped
    And the seller moves the return "R1" to REFUNDED
    Then the return "R1" reads REFUNDED
    When payment is started again
    Then within the settle window the payment read by "b1" is PARTIALLY_REFUNDED with 200000 refunded
    And within the settle window the seller has exactly 1 REFUND_DEDUCTION of -200000 referencing the return "R1"
