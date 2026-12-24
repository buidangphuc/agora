@auth @buyer @account_deletion @slow @overlay_account_deletion
Feature: Erasing an account removes its email address from every database
  Short-window stack: compose/account-deletion.override.yaml on identity (change account-email).

  Scenario: Account email: The address of an erased account is gone from both databases
    Given a visitor registers through the gateway with an email address
    And the token of the mailed link is sent to ConfirmEmail without a session
    And the user asks for another address that stays pending
    When the user requests account deletion and the window passes
    Then neither address is found in identity_db or notification_db
    And no mail row of the user is left in either database
