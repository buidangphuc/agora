@tracking @analytics
Feature: The shop reports activation and loop events once, after the server accepted the action
  Registering, logging in, favoriting, sharing, following a shop, redeeming a referral code,
  checking in daily and subscribing to an alert each emit one TrackingEvent on analytics.events
  (and a GA4 dataLayer entry where the spec names one), only after the server succeeded, never
  for a failure, a removal or a guest (frontend-loop-events).

  # ── Activation ────────────────────────────────────────────────────────

  Scenario: Loop events: registering emits one sign_up event with the new principal
    Given the browser records tracking beacons
    When a visitor registers a new buyer account on the register page and lands on the home page
    Then exactly 1 "sign_up" event is on analytics.events for the principal within 10 seconds
    And the event property "method" equals "password"
    And window.dataLayer holds exactly 1 "sign_up" entry with method "password"

  @needsBuyer @needsListing
  Scenario: Loop events: favoriting emits one favorite event and the add_to_wishlist dataLayer entry
    Given the browser records tracking beacons
    And a buyer is logged in
    When the buyer clicks the heart on the seeded listing page
    Then exactly 1 "favorite" event for the seeded listing is on analytics.events for the principal within 10 seconds
    And window.dataLayer holds exactly 1 "add_to_wishlist" entry for the seeded listing
