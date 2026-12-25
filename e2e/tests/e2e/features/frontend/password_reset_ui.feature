@auth @buyer
Feature: A forgotten password is replaced through a mailed link
  The link carries its token in the URL fragment. The new password ends every session of the account
  (change password-reset-by-email).

  Scenario: Password reset: A buyer sets a new password from the mailed link
    Given a buyer with a confirmed email address
    And the buyer has two sessions and an unused hand-off code
    When the buyer asks for a reset link in the browser
    And the buyer opens the mailed reset link
    Then the address bar of the reset page holds no token
    When the buyer sets a new password
    Then the login page is open without a session
    And both sessions are refused at refresh and at the gateway
    And the hand-off code is refused
    And the old password is refused and the new one signs in
    And the reset link is refused the second time
