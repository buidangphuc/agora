@fintech
Feature: Payouts draw only on proceeds outside the refund window
  withdrawable = max(0, balance - held); a refund consumes the held amount it was held for;
  refusals say why without revealing amounts; the window is configured and validated at startup.
  The short-window overlay platform-e2e/compose/payment-ledger.override.yaml (PAYOUT_HOLD_WINDOW=20s
  on team-payment) is what lets a scenario wait the window out; scenarios that do are @destructive.
  (port-payment-ledger-integrity / seller-payout-holdback)

  Scenario: Fresh sale proceeds cannot be paid out
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    When the seller requests a wallet payout of 100000
    Then the call fails with "failed_precondition"
    And the seller's ledger has no PAYOUT entry
    And both GetWalletBalance and GetSellerWallet return 475000

  Scenario: An invalid hold window refuses to start
    When the team-payment image is started with PAYOUT_HOLD_DAYS=-1, with PAYOUT_HOLD_DAYS=abc and with PAYOUT_HOLD_WINDOW=soon
    Then each container exits non-zero and its log names the offending key
