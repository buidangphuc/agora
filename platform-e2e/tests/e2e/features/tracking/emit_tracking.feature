@tracking @buyer
Feature: Browsing actions emit tracking events
  As the platform, a browsing action (view / click / add-to-cart / impression)
  is collected at the gateway edge and published as a TrackingEvent envelope on
  the analytics.events Kafka topic — best-effort, never blocking the browser.

  @needsBuyer @needsListing
  Scenario: A browsing beacon becomes a tracking event on analytics.events
    Given a buyer is logged in
    And a listing has been seeded via the API
    When the gateway receives a valid track beacon for a product view
    Then exactly one EventEnvelope of type "platform.analytics.v1.TrackingEvent" is published to the "analytics.events" topic
    And its payload is a TrackingEvent with EventType "EVENT_TYPE_VIEW" carrying the listing id, session id and page path

  @needsBuyer @needsListing
  Scenario: Authenticated browsing attributes the event via the envelope
    Given a buyer is logged in
    And a listing has been seeded via the API
    When a logged-in buyer's view beacon is collected at the gateway
    Then the produced EventEnvelope principal identifies the buyer
    And the TrackingEvent payload contains no authenticated user id in its own fields

  @needsBuyer @needsListing
  Scenario: Impression and click beacons keep their placement attribution and the seller funnel counts them
    Given a buyer is logged in
    And a listing has been seeded via the API
    When the gateway receives an impression and a click beacon with placement "home.recs" for the listing
    Then both beacons are published to the "analytics.events" topic carrying placement "home.recs"
    And the seller analytics funnel counts the impression
