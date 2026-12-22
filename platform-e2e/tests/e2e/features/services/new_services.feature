Feature: New backend services API round-trips
  These four services have thin/no UI, so they are exercised directly through
  the team-gateway Connect/JSON API (POST /<package.Service>/<Method>).

  Scenario: A buyer reaches the service through the gateway
    Given an authenticated buyer
    When the buyer creates a referral code
    Then GetMyReferral returns that same code
    And listing referral rewards succeeds
    And GetMyReferral without a token is refused as unauthenticated with "authentication required"

  Scenario: A created share link resolves back to its target with OG meta
    Given an authenticated seller
    When the seller creates a share link for target "listing" "listing_001"
    Then resolving the short code returns target "listing" "listing_001"
    And the resolved link carries OG meta
    And the resolved link has click count 1
