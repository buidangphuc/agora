Feature: UserErased blanks the creator of the user's share links
  team-referral consumes identity.events in its erasure group and sets created_by to the empty string for
  the erased user's links; the links keep resolving. created_by is not exposed by any RPC, so the
  only direct read is referral_db.share_links.
  (change engagement-side-integrity)

  Scenario: The creator is blanked and the link keeps working
    Given a share link creator "C"
    And "C" created a share link for target type "listing" and id "listing_erasure_001"
    And an anonymous caller created a share link for target type "listing" and id "listing_anonymous_001"
    And the share link of "C" records "C" as its creator
    When a UserErased event for "C" is consumed by team-referral
    Then the share link of "C" records no creator
    And the share link of "C" still resolves to target type "listing" and id "listing_erasure_001"
    And the anonymous share link still resolves to target type "listing" and id "listing_anonymous_001"
