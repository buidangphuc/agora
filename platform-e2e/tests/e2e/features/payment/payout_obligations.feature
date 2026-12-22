@fintech
Feature: GetPayoutObligations reports a seller's wallet money and pending payouts
  PaymentService.GetPayoutObligations is service-only (scope payment.internal.read) and not
  routed at the gateway. Credits are aged past the hold window with the short-window overlay
  platform-e2e/compose/payment-ledger.override.yaml (PAYOUT_HOLD_WINDOW=20s), like the other
  payout features. (change commerce-user-erasure)

  @destructive
  Scenario: PAY-1 Balance, hold and pending payouts are reported
    Given a seller "S" with a wallet credit that has aged past the hold window
    And "S" has a fresh wallet credit inside the hold window
    And "S" has 2 pending bank payouts of 50000
    When the identity service calls GetPayoutObligations for "S"
    Then the payout obligations are held the fresh credit, available the balance minus held, pending payouts 2
