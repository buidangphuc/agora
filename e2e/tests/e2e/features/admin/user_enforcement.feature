@admin @auth
Feature: User enforcement
  An admin bans a user through AccountAdminService. The change is audited and ends the user's access
  within a minute. Scenario names echo the spec scenarios of
  openspec/changes/archive/2026-10-18-identity-user-enforcement. The refusal is paired with a positive
  control so it cannot pass vacuously.

  Scenario: User enforcement edge: Banned user's token is rejected within a minute
    Given the seeded admin and a buyer signed in on 1 devices
    And another active buyer
    Then the buyer's access token is accepted
    When the admin bans the buyer with reason code "scam"
    Then audit holds exactly 1 user.set_status event for the buyer by the admin with status "banned"
    And within 60 seconds the buyer's old access token is rejected as unauthenticated
    And the other active buyer's access token is still accepted
