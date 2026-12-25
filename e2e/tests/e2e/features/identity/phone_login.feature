@auth @buyer
Feature: Logging in with a phone number or a confirmed email address
  A phone number has one account in every spelling, an address logs in once it is confirmed, and repeated
  wrong passwords for one login slow down (change phone-email-login).

  Scenario: Phone login: A buyer signs in with the phone number and with the confirmed address
    Given a visitor signed up with a phone number and an address that is not confirmed
    Then the address does not log in
    When the mailed link confirms the address
    Then the phone number in every spelling and the address in upper case open sessions of one account

  Scenario: Login back-off: The gateway slows a guesser down
    Given a registered buyer whose password is being guessed
    When wrong passwords for the buyer arrive without a pause
    Then the first five answers are unauthenticated and a later one is resource_exhausted
    And the right password signs in once the block has ended
