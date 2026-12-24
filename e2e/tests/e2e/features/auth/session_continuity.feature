@auth @buyer
Feature: Frontend session continuity
  As a signed-in shopper
  I want the storefront to renew my session silently and end it for real on logout
  So that I stay signed in for up to 30 days without seeing a login form

  # S5
  Scenario: S5 Expired access, valid refresh
    Given a buyer with a live gateway session
    And the browser holds a session cookie that expired a minute ago and the refresh cookie
    When the visitor loads the home page counting navigations
    Then the page renders signed in without a second navigation
    And the document was requested exactly once
    And the browser session cookie is a usable token of the same session
    And the agora_refresh cookie was rotated and still works
    And the agora_refresh cookie keeps the attributes of a login
