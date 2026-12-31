@order
Feature: An approved RMA return refunds the buyer exactly once
  order records a refunded return as one ReturnRefunded fact in the same transaction, and
  payment applies it once to the order's payment and the seller's ledger. A return can never
  take back more than the order and the payment still allow.
  (payment-refund-model / return-refund-settlement)

  Scenario: An RMA refund refunds the buyer and deducts the seller
    Given a seller with a listing whose order pays 500000
    And "b1" has paid an order of the listing and the seller is credited
    And "b1" requests the return "R1" of 200000
    When the seller approves the return "R1"
    And the seller decides the refund of the return "R1"
    Then within the settle window the payment read by "b1" is PARTIALLY_REFUNDED with 200000 refunded
    And the payment lists 1 RETURN refund whose source id is the return "R1"
    And within the settle window the seller has exactly 1 REFUND_DEDUCTION of -200000 referencing the return "R1"
