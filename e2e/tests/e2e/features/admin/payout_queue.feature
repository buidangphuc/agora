@admin @fintech
Feature: Admin payout queue in the browser (admin-payout-queue)
  /admin/payouts lists the payouts sellers requested, oldest first; an admin completes a payout after
  paying it, or rejects it with a reason the seller reads. Every resolve is audited first. The payout
  needs an aged credit, so the scenario uses e2e/compose/standing.yaml (PAYOUT_HOLD_WINDOW=20s).

  # @destructive: waits the hold window out (needs standing.yaml). Serial lane only.
  @destructive
  Scenario: Payout queue: An admin completes one payout and rejects the other
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose credit has aged past the hold window
    And the seller is verified through the KYC RPCs
    When the seller requests payouts of 100000 and 150000 on the wallet page
    Then the payout queue lists both payouts oldest first
    When an admin completes the payout of 100000 on the payout page
    And an admin rejects the payout of 150000 on the payout page with the reason "Sai số tài khoản"
    Then the seller has exactly 1 PAYOUT entry of -100000 with status COMPLETED
    And the seller has exactly 1 PAYOUT entry of -150000 with status REJECTED
    And the seller has exactly 1 PAYOUT entry of 150000 with status REJECTED
    And the seller's balance is 375000
    And the seller has no pending payout
    And audit holds 1 payment.resolve_payout event for each payout
    And the wallet page of the seller shows the rejected payout with the reason "Sai số tài khoản"
    When an admin completes the payout of 100000 again
    Then the call succeeds
    And the answer says that the payout was already resolved
    And the seller has exactly 1 PAYOUT entry of -100000 with status COMPLETED
    And the seller's balance is 375000
