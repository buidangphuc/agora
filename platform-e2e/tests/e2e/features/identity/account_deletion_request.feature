@auth @buyer @account_deletion
Feature: A signed-in user schedules, inspects and cancels account deletion
  PrivacyService.RequestAccountDeletion needs the caller's password, schedules erasure 48 h out and
  GetAccountDeletionStatus and CancelAccountDeletion act on the caller's own state only
  (change identity-account-deletion).

  @deletion_default
  Scenario: Buyer with no obligations schedules deletion
    Given the stack runs with the default 48 hour cancel window
    And a signed-in buyer "A" with no obligations
    When "A" requests account deletion with the correct password
    Then the request succeeds with erase_after equal to the request time plus 48 hours within 5 seconds
    And the deletion status of "A" is pending with the same erase_after

  Scenario: Wrong password schedules nothing
    Given a signed-in buyer "A" with no obligations
    When "A" requests account deletion with the password "definitely-not-the-password"
    Then the call fails with code "permission_denied"
    And the deletion status of "A" is not pending

  Scenario: Cancel within the window
    Given a signed-in buyer "A" with no obligations
    And "A" has requested account deletion
    When "A" cancels account deletion
    Then the deletion status of "A" is not pending
    And "A" can still sign in
