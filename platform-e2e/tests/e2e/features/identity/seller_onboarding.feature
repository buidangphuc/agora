@auth @seller
Feature: Seller onboarding
  A signed-in buyer accepts the current seller terms through BecomeSeller and is a seller at once.

  Scenario: Seller onboarding: a signed-in buyer becomes a seller through the gateway
    Given a registered buyer who cannot create listings
    When the buyer calls BecomeSeller with the current terms version
    Then the call succeeds with a token carrying listing.write
    And creating a listing with that token no longer fails permission denied
    And the new token keeps the session id of the caller and carries listing.write
    And the buyer's roles are buyer and seller
    And the user row holds the current terms version and an acceptance time within 5 seconds of the call

  Scenario: Seller onboarding: a revoked session cannot mint a token
    Given a registered buyer who cannot create listings
    And the buyer's first session is revoked from a second session
    When the buyer calls BecomeSeller with the revoked session's token
    Then the call fails with unauthenticated
    And the buyer's roles are buyer only
    And no UserRoleGranted event is published for the buyer
    And the buyer can still become a seller with the current terms version

  Scenario: Seller onboarding: the first grant emits one event
    Given a registered buyer who cannot create listings
    When the buyer calls BecomeSeller with the current terms version
    Then exactly one UserRoleGranted event with role seller reaches identity.events within 10 seconds
    And the call succeeds with a token carrying listing.write
    And exactly one auth.become_seller audit entry exists for the buyer
    And the auth.become_seller entry has the buyer as actor and only the terms version and result granted as metadata

  @destructive
  Scenario: Seller onboarding: audit unavailable is refused through the gateway
    Given a registered buyer who cannot create listings
    And team-audit is stopped for seller onboarding
    When the buyer calls BecomeSeller with the current terms version
    Then the call fails with unavailable
    And the BecomeSeller error carries reason "AUDIT_UNAVAILABLE" and domain "identity.platform"
    And the response carries no token
    And the buyer's roles are buyer only
    And no UserRoleGranted event is published for the buyer
    When the buyer refreshes the session with the refresh token issued at login
    Then the refreshed token has no listing.write
