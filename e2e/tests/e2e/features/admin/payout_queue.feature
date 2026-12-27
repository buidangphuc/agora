@admin @fintech
Feature: Admin payout queue in the browser (admin-payout-queue)
  /admin/payouts lists the payouts sellers requested, oldest first; an admin completes a payout after
  paying it, or rejects it with a reason the seller reads. Every resolve is audited first. The payout
  needs a sale past its return window, so the environment runs with a short RETURN_WINDOW.

  # @destructive: waits the return window out. Serial lane only.
  @destructive
  Scenario: Payout queue: An admin completes one payout and rejects the other
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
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

  @destructive
  Scenario: Payout queue: The money of a banned seller
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    And the seller has requested a payout of 100000
    When the admin bans the seller through SetUserStatus
    And an admin completes the payout of the banned seller on the payout page with the release
    Then the payout of the banned seller is completed
    And audit holds the release of the payout of the banned seller
