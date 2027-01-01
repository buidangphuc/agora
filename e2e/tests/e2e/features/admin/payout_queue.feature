@admin @fintech
Feature: Admin payout queue in the browser (admin-payout-queue)
  /admin/payouts lists the payouts sellers requested, oldest first; an admin approves a payout, pays it
  with the transfer code of the system or rejects it with a reason the seller reads, and records when
  the bank returns it. Every decision is audited first. The payout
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
    When an admin approves the payout of 100000 on the payout page
    Then the payout of 100000 waits for its transfer
    When an admin records the transfer of the payout of 100000 on the payout page
    And an admin rejects the payout of 150000 on the payout page for wrong bank details
    Then the seller has exactly 1 PAYOUT entry of -100000 with status COMPLETED
    And the seller has exactly 1 PAYOUT entry of -150000 with status REJECTED
    And the seller has exactly 1 PAYOUT entry of 150000 with status REJECTED
    And the seller's balance is 375000
    And the seller has no pending payout
    And audit holds the approval and the transfer of the first payout and the rejection of the second
    And the wallet page of the seller shows the transfer code of the first and the reason of the second
    When an admin records the same transfer of the payout of 100000 again
    Then the call succeeds
    And the answer says that the payout was already resolved
    And the seller's balance is 375000
    Given the seller has requested a payout of 120000
    And the payout of 120000 is approved
    When an admin opens the transfer of the payout of 120000 on the payout page
    And a colleague records that the payout of 120000 was not sent
    And the admin confirms the transfer
    Then the dialog stays open with the transfer code and says that the money is back
    And the seller has exactly 1 PAYOUT entry of -120000 with status FAILED
    And the seller has exactly 1 PAYOUT entry of 120000 with status FAILED
    And the seller's balance is 375000

  @destructive
  Scenario: Payout queue: The bank returns a payout that was paid
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    And the seller has requested a payout of 100000
    And the payout is approved and paid
    When an admin records on the payout page that the bank returned the payout
    And the same return is recorded again
    Then the answer says that the payout was already resolved
    And the seller has exactly 1 PAYOUT entry of -100000 with status FAILED
    And the seller has exactly 1 PAYOUT entry of 100000 with status FAILED
    And the seller's balance is 475000
    And the seller is told once each of the approval, the transfer and the return

  @destructive
  Scenario: Payout queue: The money of a banned seller
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    And the seller has requested a payout of 100000
    When the admin bans the seller through SetUserStatus
    And an admin approves the payout of the banned seller on the payout page with the release
    And an admin records the transfer of the payout of the banned seller on the payout page
    Then the payout of the banned seller is completed
    And audit holds the release at the approval and not at the transfer
