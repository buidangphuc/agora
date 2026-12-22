@fintech
Feature: A refund comes out of the credited seller's wallet exactly once
  Each refund of a payment is identified by its refund id and deducts the refunded amount only for
  money the seller was credited, in either arrival order, is never blocked by balance or hold, and
  a cancel of a paid order refunds the buyer's remainder and deducts the seller automatically.
  Every refund below passes a refund id; deductions reference the refund, not the payment.
  (port-payment-ledger-integrity, modified by payment-refund-model / seller-refund-deduction)

  Scenario: Cancelling a credited paid order refunds the buyer and deducts the seller
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    When "b1" cancels the order
    Then within the settle window the payment read by "b1" reads REFUNDED with a refunded amount of 500000
    And within the settle window the seller has exactly 1 REFUND_DEDUCTION entry of -500000
    And the REFUND_DEDUCTION entry references the cancel refund of the order
    And the seller's balance is back to its value before the payment

  # @destructive: stops team-payment (docker stop) while the cancel is recorded; serial lane only.
  @destructive
  Scenario: A cancel while team-payment is stopped is refunded when it restarts
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And team-payment is stopped
    When "b1" cancels the order
    And team-payment is started again
    Then within the settle window the payment read by "b1" is REFUNDED
    And within the settle window the seller has exactly 1 REFUND_DEDUCTION entry of -500000
