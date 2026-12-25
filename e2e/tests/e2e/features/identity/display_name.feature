@auth @buyer
Feature: Other people see a display name, never a login
  The name is copied when a review or a message is written; without a name both show a neutral label
  (change phone-email-login).

  Scenario: Display name: A buyer sets a name that others see
    Given a buyer who sets a display name and a buyer without one
    When both buyers review a product and write to its seller
    Then the review and the message of the first buyer show the display name
    And the review and the message of the second buyer show the neutral labels
