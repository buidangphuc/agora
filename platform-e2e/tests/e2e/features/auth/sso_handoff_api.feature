@auth @handoff
Feature: One-time hand-off code through the gateway
  As a user signed in on one app
  I want a single-use code that opens my session on the other app
  So that I do not have to sign in twice and no refresh token is shared

  Scenario: Authenticated user mints a code for the seller app
    Given a signed-in buyer
    When the buyer mints a code for the seller app
    Then the mint succeeds with a 43-character base64url code
    And the code expires 60 seconds after the gateway clock
    And the hand-off table holds one row keyed by the SHA-256 of the code and no row contains the plaintext

  @destructive
  Scenario: Audit down blocks the mint
    Given a signed-in buyer
    And team-audit is stopped
    When the buyer mints a code for the seller app
    Then the call fails with "unavailable"
    And the hand-off table holds no row for the buyer
    When team-audit is started again
    Then a mint for the seller app by the same buyer then succeeds

  Scenario: Valid code opens a new session for the target app
    Given a signed-in buyer
    And a fresh seller-target code of the buyer
    When the code is redeemed for the seller app
    Then the redeem returns an access token and a refresh token
    And the new session's sid differs from the source sid
    And the source session still refreshes normally
    And team-audit holds one "auth.handoff_redeem" entry for the buyer
    And that entry names the seller app with result "ok" and carries no code, hash or sid
    When the source session is logged out
    Then the derived session still refreshes successfully

  Scenario: Reused code is refused
    Given a signed-in buyer
    And a fresh seller-target code of the buyer
    And the code is redeemed for the seller app
    When the code is redeemed for the seller app again
    Then the last call is 401 "unauthenticated"
    And the buyer's active sessions changed by 1

  @destructive
  Scenario: Audit down blocks the redeem and keeps the code usable (accepted oracle)
    Given a signed-in buyer
    And a fresh seller-target code of the buyer
    And team-audit is stopped
    When the code is redeemed for the seller app
    Then the call fails with "unavailable"
    And the buyer's active sessions changed by 0
    When team-audit is started again
    Then the code redeems successfully within its TTL
