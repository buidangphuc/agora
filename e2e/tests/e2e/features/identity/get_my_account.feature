@auth
Feature: GetMyAccount returns the caller's own account
  AuthService.GetMyAccount takes no request fields and answers from the verified Principal only.

  Scenario: A signed-in user reads their own account
    Given a registered buyer
    When the buyer calls GetMyAccount through the gateway
    Then the response user id is that buyer's id
    And created_at is within 5 seconds of the registration time
