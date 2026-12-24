@auth @buyer @account_deletion @slow @overlay_account_deletion
Feature: The sweeper erases an account after erase_after and publishes UserErased
  Short-window stack: compose/account-deletion.override.yaml on identity
  (ACCOUNT_DELETION_CANCEL_WINDOW=20s, ACCOUNT_ERASURE_SWEEP_INTERVAL=2s).
  Identity data is anonymised or deleted, proof rows stay, one UserErased reaches identity.events and
  the former credentials stop working (change identity-account-deletion).

  Scenario: UserErased is written in the same transaction
    Given the stack runs with the short deletion window override
    And a signed-in seller "U" with an address and two sessions
    When "U" requests account deletion with the correct password and the window passes
    Then exactly one UserErased event for "U" is on identity.events carrying the roles held before erasure
    And the user row of "U" has status deleted
