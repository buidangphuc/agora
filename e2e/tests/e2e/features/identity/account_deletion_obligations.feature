@auth @buyer @seller @account_deletion
Feature: Open obligations block account deletion with a named reason
  Open orders, a wallet balance and the like stop the request with FAILED_PRECONDITION naming the
  blocker category only (change identity-account-deletion).

  Scenario: Open order blocks deletion
    Given a signed-in buyer "A" with an open order
    When "A" requests account deletion with the correct password
    Then the call fails with code "failed_precondition"
    And the failure message names open orders
    And the deletion status of "A" is not pending

  # @destructive: waits the payout hold window out (needs standing.yaml). Serial lane only.
  @destructive
  Scenario: Wallet debt blocks deletion
    Given a signed-in seller "S" whose sale of 500000 was paid out and then refunded
    When "S" requests account deletion with the correct password
    Then the call fails with code "failed_precondition"
    And the failure message names the wallet debt without an amount
    And the deletion status of "S" is not pending
