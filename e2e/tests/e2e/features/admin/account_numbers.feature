@admin @observability
Feature: The admin sees real account numbers
  The counts come from the accounts of identity, not from browser beacons (change account-numbers). Other
  scenarios register accounts at the same time, so the numbers rise by at least the ones made here.

  Scenario: Account numbers: New accounts and answers reach the admin
    Given the admin has read the account numbers
    When three buyers sign up, one accepts personalisation, one refuses and one does nothing
    Then the new accounts rise by at least 3 and each of the three answers by at least 1
    And the cockpit shows the account panel
