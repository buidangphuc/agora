@auth @labeler_role
Feature: The labeler role, CreateLabeler, the forced first-login password change and the service-only consent read
  team-identity defines the labeler role (scope eval.label), an admin creates labelers with a one-time password that
  must be replaced at first login, and team-eval reads consent through a service-only lookup
  (change eval-labeler-role, capability identity-labeler-role). CreateLabeler and GetUserConsent are called on
  team-identity over internal gRPC; login, refresh and password change go through the gateway.

  Scenario: Admin creates a labeler
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the call succeeds with a non-empty user_id and one_time_password
    And ListUsers by that username returns exactly 1 user with roles "labeler" and status ACTIVE
    And team-audit holds exactly 1 labeler.create event for the new user id within 5 seconds
    And that event has target_type "user", the admin as actor and the new user id as target

  Scenario: Login with the one-time password signals a forced change
    Given a labeler "L" created by the admin
    When "L" logs in with the one-time password
    Then the AuthResult has must_change_password true
    And the token carries an empty scope list and no "eval.label"
    When "L" changes the password to a valid new one
    Then the ChangePassword call succeeds
    And a following Login of "L" returns must_change_password false
    When "L" logs in with the new password
    Then the AuthResult has must_change_password false
    And the token scopes equal "eval.label"
    And logging in with the one-time password fails unauthenticated

  @destructive
  Scenario: Audit store down refuses the creation
    Given team-audit is stopped
    When the "admin" principal calls CreateLabeler with a fresh username
    Then the call fails UNAVAILABLE
    And no one-time password was returned
    And no account exists for that username and no labeler row was added
