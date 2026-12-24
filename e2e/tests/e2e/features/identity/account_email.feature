@auth @buyer
Feature: An account email address is confirmed through a mailed link
  Registration with an address asks the notification service for one mail. The mock sender stores the
  mail, the token of its link confirms the address once, and neither the address nor the token reaches a log
  (change account-email).

  Scenario: Account email: A registered address is confirmed through the mailed link
    Given a visitor registers through the gateway with an email address
    When the token of the mailed link is sent to ConfirmEmail without a session
    Then GetMyAccount shows the address as confirmed and none as pending
    And the same token is refused the second time
    And the logs of identity and notification hold neither the address nor the token
