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

  # S9
  Scenario: S9 Refresh rejected (error) revoked cookie
    Given a buyer with a live gateway session
    And the buyer's session has been revoked
    And the browser holds a session cookie that expired a minute ago and the refresh cookie
    When the visitor loads the home page
    Then the page renders anonymous
    And the browser holds no session cookie
    And the browser holds no agora_refresh cookie

  # S27
  Scenario: S27 Grace replay renews the refresh cookie
    Given a buyer with a live gateway session
    And the session already rotated its refresh token once
    And the browser holds the first refresh token and no session cookie
    When the visitor loads the home page
    Then the page renders signed in without a second navigation
    And the browser session cookie is a usable token of the same session
    And the agora_refresh cookie holds the live refresh token of the session

  # S18
  Scenario: S18 Parallel requests share one refresh cookie
    Given a buyer with a live gateway session
    When 2 requests for the home page carry the same refresh cookie and no session cookie at once
    Then every response renders signed in
    And the buyer's session is still active
    And a refresh token handed back to the browser still works
