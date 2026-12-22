@auth @buyer
Feature: Session refresh with a rotating refresh token
  As a signed-in buyer
  I want my session to renew itself without signing in again
  And I want a stolen or replayed refresh token to end the session
  So that I stay signed in safely for up to 30 days

  Scenario: Successful rotation keeps the session id
    Given a buyer who has logged in and holds a refresh token
    When the buyer refreshes with the current refresh token
    Then the refresh returns an access token for the original session id
    And the refresh returns a different refresh token expiring in 30 days
    And the refresh needed no Authorization header

  @slow
  Scenario: Reuse after the grace window revokes the session
    Given a buyer signed in on a second device and holding a refresh token on the first
    When the buyer refreshes 1 times in sequence
    And 11 seconds pass
    And the buyer replays the first refresh token
    Then the refresh is rejected as unauthenticated
    And the latest refresh token is rejected as unauthenticated
    And the first device's session is not active in the second device's session list
