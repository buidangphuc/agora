@auth
Feature: User Logout Flow
  As an authenticated user
  I want to log out of my session from the global header
  So that my account is securely disconnected from the device

  Scenario: Authenticated user logs out via header
    Given a buyer is logged in
    When the user opens the home page
    And the user clicks the logout button
    Then the header displays the login and register links
    Given a buyer with a live gateway session
    And the browser holds the real session cookie and the refresh cookie
    And the visitor loads the home page
    When the shopper clicks logout
    Then the shopper lands on the home page anonymous
    And the browser holds no session cookie
    And the browser holds no agora_refresh cookie
    And the gateway rejects the old access token
    And the gateway rejects the refresh token
