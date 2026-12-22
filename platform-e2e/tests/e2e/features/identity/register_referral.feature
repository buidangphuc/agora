@auth
Feature: Register carries a referral code and announces the new user
  Register accepts an optional bounded referral code that never changes the response, and
  every successful registration publishes one UserRegistered event on identity.events.

  Scenario: Register with a well-formed code succeeds
    When a visitor registers a new username with referral code "AB12cd_-"
    Then Register succeeds with the same response shape as without a code
    And the UserRegistered event for the new user carries referral code "AB12cd_-"
    And exactly one UserRegistered event for the new user is published
    And its registered_at is within 5 seconds of the account's created_at

  @destructive
  Scenario: Register does not depend on downstream services
    Given team-referral, team-promotion and Kafka are stopped
    When a visitor registers a new username with referral code "DOWN1"
    Then Register succeeds within the existing Register latency budget
    When Kafka is started again
    Then the UserRegistered event for the new user carries referral code "DOWN1"
