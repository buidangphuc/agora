Feature: New backend services API round-trips
  These four services have thin/no UI, so they are exercised directly through
  the gateway Connect/JSON API (POST /<package.Service>/<Method>).

  Scenario: A buyer reaches the service through the gateway
    Given an authenticated buyer
    When the buyer creates a referral code
    Then GetMyReferral returns that same code
    And listing referral rewards succeeds
    And GetMyReferral without a token is refused as unauthenticated with "authentication required"
