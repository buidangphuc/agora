@tracking @buyer
Feature: Browsing actions emit tracking events
  As the platform, a browsing action (view / click / add-to-cart / impression)
  is collected at the gateway edge and published as a TrackingEvent envelope on
  the analytics.events Kafka topic — best-effort, never blocking the browser.

  @needsBuyer @needsListing
  Scenario: Impression and click beacons keep their placement attribution and the seller funnel counts them
    Given a buyer is logged in
    And a listing has been seeded via the API
    When the gateway receives an impression and a click beacon with placement "home.recs" for the listing
    Then the recommendation report counts the impression and the click under placement "home.recs"
    And the seller analytics funnel counts the impression
