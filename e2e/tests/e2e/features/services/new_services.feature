Feature: Referral service access through the gateway
  Exercised directly through the gateway Connect/JSON API (POST /<package.Service>/<Method>).
  This is the denied-access probe of referral: a caller without a token gets nothing.

  Scenario: A buyer reaches the service through the gateway
    Given an authenticated buyer
    When the buyer creates a referral code
    Then GetMyReferral returns that same code
    And listing referral rewards succeeds
    And GetMyReferral without a token is refused as unauthenticated with "authentication required"
