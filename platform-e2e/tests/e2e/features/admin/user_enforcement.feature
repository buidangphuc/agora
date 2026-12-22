@admin @auth
Feature: User enforcement
  An admin restricts, suspends or bans a user through AccountAdminService. The change is
  audited first, revokes the user's sessions, ends their access within a minute, and is
  enforced again at login and refresh. Scenario names echo the spec scenarios of
  openspec/changes/archive/2026-10-18-identity-user-enforcement. Every refusal is paired with a positive
  control so it cannot pass vacuously.

  Scenario: User enforcement: Ban writes one audit event and revokes sessions
    Given the seeded admin and a buyer signed in on 3 devices
    When the admin bans the buyer with reason code "scam"
    Then the ban succeeds and reports as many sessions revoked as the buyer had
    And the admin sees the buyer as "banned" with reason "scam"
    And team-audit holds exactly 1 user.set_status event for the buyer by the admin with status "banned"

  Scenario: Login enforcement: Banned user is refused after a correct password
    Given the seeded admin and a buyer signed in on 1 devices
    And another active buyer
    When the admin bans the buyer with reason code "scam"
    And the buyer logs in with the correct password
    Then the login is refused as "permission_denied" with the generic locked message
    And the other active buyer logs in with the correct password successfully

  Scenario: User enforcement: Refresh tokens of revoked sessions are dead
    Given the seeded admin and a buyer signed in on 1 devices
    And another active buyer
    When the admin bans the buyer with reason code "scam"
    Then the buyer's earlier refresh token is refused as "unauthenticated"
    And the other active buyer's refresh token still works

  Scenario: User enforcement edge: Banned user's token is rejected within a minute
    Given the seeded admin and a buyer signed in on 1 devices
    And another active buyer
    Then the buyer's access token is accepted
    When the admin bans the buyer with reason code "scam"
    Then within 60 seconds the buyer's old access token is rejected as unauthenticated
    And the other active buyer's access token is still accepted

  Scenario: User enforcement edge: Banned user's open stream ends
    Given the seeded admin and a buyer signed in on 1 devices
    And another active buyer
    And both buyers hold an open notification stream
    When the admin bans the buyer with reason code "scam"
    Then within 60 seconds the banned buyer's stream ends
    And the other active buyer's stream is still open
