@auth @buyer
Feature: Password reset privacy and session revocation on password change
  As a user
  I want a reset request to reveal nothing about which usernames exist
  And I want changing my password to cut off every other device
  So that a stolen session does not survive a password change

  Scenario: Password reset for an unknown username reports success
    Given a registered buyer
    When a password reset is requested from the identity service for an unknown username
    And a password reset is requested from the identity service for the registered buyer
    Then both password reset answers succeed with the same shape
    And the unknown username answer carries no reset token

  Scenario: Changing the password revokes the other sessions
    Given a buyer signed in on two sessions each holding a refresh token
    When the buyer changes the password from the first session
    Then refreshing with the second session's refresh token is rejected as unauthenticated
    And refreshing with the first session's refresh token still succeeds
