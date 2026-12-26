@auth @buyer
Feature: Logging in with a phone number or a confirmed email address
  A phone number has one account in every spelling, and an address logs in once it is
  confirmed (change phone-email-login).

  Scenario: Phone login: A buyer signs in with the phone number and with the confirmed address
    Given a visitor signed up with a phone number and an address that is not confirmed
    Then the address does not log in
    When the mailed link confirms the address
    Then the phone number in every spelling and the address in upper case open sessions of one account
