@auth @buyer
Feature: Asking for a password reset reveals nothing about the accounts
  RequestPasswordReset answers before any lookup, and only an account with a confirmed address gets a mail
  (change password-reset-by-email).

  Scenario: Password reset: An unknown username gets the same answer as a known one and no mail
    Given a buyer with a confirmed email address
    And another buyer whose address is not confirmed
    When a visitor asks for a password reset for an unknown username and for both buyers
    Then the three answers are identical
    And only the buyer with the confirmed address gets a reset mail
