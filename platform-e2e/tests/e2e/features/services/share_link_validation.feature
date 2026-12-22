Feature: Share link creation validates the target
  CreateShareLink accepts only the target types listing, shop, seller and referral, caps target_id
  at 128 runes and refuses with InvalidArgument before anything is stored. Everything runs through
  the gateway.
  (change engagement-side-integrity)

  Scenario: A target type outside the allow-list is refused
    Given a share link creator "C"
    When "C" creates a share link for target type "storefront" and id "shop_001"
    Then the share call is refused with code "invalid_argument"

  Scenario: A target id is capped at 128 runes
    Given a share link creator "C"
    When "C" creates a share link for target type "listing" and an id of 129 characters
    Then the share call is refused with code "invalid_argument"
    When "C" creates a share link for target type "listing" and an id of 128 characters
    Then the share call succeeds with a short code
    And resolving that short code returns the 128 character id
