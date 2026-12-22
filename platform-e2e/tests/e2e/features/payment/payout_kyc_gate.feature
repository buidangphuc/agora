@fintech
Feature: Payouts require a VERIFIED seller
  RequestPayout and RequestWalletPayout read the caller's KYC status from team-verification and
  proceed only for VERIFIED; any other status fails FAILED_PRECONDITION "seller verification
  required" before any ledger or payout row is written, and an unreadable status fails closed
  with UNAVAILABLE. Authorization and validation errors keep their codes and run before the gate.
  Aged-credit scenarios need platform-e2e/compose/payment-ledger.override.yaml (PAYOUT_HOLD_WINDOW=20s);
  scenarios that stop team-verification are @destructive (serial lane).
  (payment-payout-kyc-gate)

  # @destructive: waits the hold window out (needs payment-ledger.override.yaml). Serial lane only.
  @destructive
  Scenario: Verified seller requests a wallet payout
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose credit has aged past the hold window
    And the seller is verified through the KYC RPCs
    When the seller requests a wallet payout of 100000
    Then the payout is accepted with a PENDING PAYOUT entry of -100000
    And the seller's ledger has exactly 1 PAYOUT entry
    When the seller requests a bank payout of 100000
    Then the call succeeds
    And the seller's payout history lists a payout of 100000

  Scenario: Seller who never submitted is refused
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And the seller has never submitted verification
    When the seller requests a bank payout of 100000
    Then the call fails with "failed_precondition" and the message "seller verification required"
    And the seller's payout history is empty
    And the seller's balance is 475000
    When the seller requests a wallet payout of 100000
    Then the call fails with "failed_precondition"
    And the seller's verification status is NOT_SUBMITTED

  Scenario: Boot fails without the verification address
    When team-payment is started with UPSTREAM_VERIFICATION_ADDR unset and then blank
    Then each container exits non-zero and its log names "UPSTREAM_VERIFICATION_ADDR"
