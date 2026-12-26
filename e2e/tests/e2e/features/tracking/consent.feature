@tracking @analytics @freshVisitor
Feature: Consent choice and edge consent stamping
  The choice lives in the first-party agora_consent cookie, first-party beacons flow regardless, and
  the edge stamps TrackingEvent.consent from the cookie alone, never from the beacon body. Google
  hosts are mocked in e2e.

  @needsListing
  Scenario: Consent change applies to later beacons only
    Given a listing has been seeded via the API
    When a visitor with no consent cookie opens the home page
    And the visitor clicks "Từ chối tất cả" on the consent banner
    And the visitor views the seeded listing and waits for the tracking queue idle window
    And the visitor grants personalization through the Cookie settings link
    And the visitor views the seeded listing and waits for the tracking queue idle window
    Then the events published for beacons sent before the change carry personalization false
    And the events published for beacons sent after the change carry personalization true and version 1
    And no beacon body has a consent key
