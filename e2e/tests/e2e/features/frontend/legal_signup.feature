@auth @buyer @legal_signup @legal_consent
Feature: Sign-up requires accepting the Terms and the Privacy Policy (change frontend-legal-pages)
  The account and its two consent rows are created at the versions the identity service currently
  requires.

  Scenario: Registering with both boxes checked records two consents
    Given the "register" page is open
    When the visitor submits the register form with both boxes checked
    Then the user lands on the home page
    And ListMyConsents for the new user returns the TERMS and PRIVACY_POLICY records at the current versions with source "register"
