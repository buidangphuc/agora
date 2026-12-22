@auth
Feature: Authentication
  As a user, I can sign in so that I can access my account.

  @smoke
  Scenario: Valid login through the UI
    Given the login page is open
    When the user logs in as the seeded buyer
    Then the user lands on the home page
    And the browser holds a session cookie lasting 3600 seconds
    And the browser holds an agora_refresh cookie that is httpOnly, lax, path "/" and lasts 2592000 seconds
    And the agora_refresh cookie is secure exactly when the session cookie is secure

  Scenario: Invalid credentials are rejected
    Given the login page is open
    When the user logs in with username "khong_ton_tai" and password "saibet123"
    Then a login error is shown
