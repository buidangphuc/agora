@auth
Feature: Registration
  As a visitor, I can create an account so that I can buy and sell.

  Scenario: Visitor registers a new buyer account
    Given the "register" page is open
    When the visitor registers a new buyer account
    Then the user lands on the home page
    And the browser holds a session cookie lasting 3600 seconds
    And the browser holds an agora_refresh cookie that is httpOnly, lax, path "/" and lasts 2592000 seconds
    And the agora_refresh cookie is secure exactly when the session cookie is secure
