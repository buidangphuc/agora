@auth @buyer
Feature: Confirming an email address in the browser
  The link carries its token in the URL fragment, which the page removes before the buyer presses the
  button (change account-email).

  Scenario: Account email: A new buyer confirms the address from the mailed link
    Given the "register" page is open
    When the visitor signs up with an email address
    And the visitor opens the mailed link
    Then the address bar holds no token
    When the visitor presses the confirm button
    Then the page reports that the address is confirmed
    And the account security page shows the address as confirmed
