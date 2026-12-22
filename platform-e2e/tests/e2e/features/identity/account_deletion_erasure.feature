@auth @buyer @account_deletion @slow @deletion_sweep_override
Feature: The sweeper erases an account after erase_after and publishes UserErased
  Short-window stack: compose/account-deletion.override.yaml on team-identity
  (ACCOUNT_DELETION_CANCEL_WINDOW=20s, ACCOUNT_ERASURE_SWEEP_INTERVAL=2s).
  Identity data is anonymised or deleted, proof rows stay, one UserErased reaches identity.events and
  the former credentials stop working (change identity-account-deletion).

  Scenario: Due account is erased
    Given the stack runs with the short deletion window override
    And a signed-in buyer "U" with an address and two sessions
    When "U" requests account deletion with the correct password and the window passes
    Then the user row of "U" has status deleted, a deleted_ and 16 hex username, an empty password hash and no roles
    And no addresses, sessions, login history, handoff codes or reset tokens remain for "U"
    When someone logs in with the former username and password of "U"
    And someone logs in with an unknown username
    Then both logins fail with the same code and message

  Scenario: UserErased is written in the same transaction
    Given the stack runs with the short deletion window override
    And a signed-in seller "U" with an address and two sessions
    When "U" requests account deletion with the correct password and the window passes
    Then exactly one UserErased event for "U" is on identity.events carrying the roles held before erasure
    And the user row of "U" has status deleted

  Scenario: Consent and seller-terms proof survive erasure
    Given the stack runs with the short deletion window override
    And a signed-in seller "U" with an address and two sessions
    And the consent record count of "U" is recorded
    When "U" requests account deletion with the correct password and the window passes
    Then the consent record count of "U" is unchanged and at least 2
