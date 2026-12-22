@tracking @analytics @freshVisitor
Feature: Consent banner, Consent Mode v2 gating of GTM, and edge consent stamping
  A first-time visitor sees a consent banner and no Google host is contacted until analytics is
  granted. The choice lives in the first-party agora_consent cookie, GTM only loads after an
  analytics grant, first-party beacons flow regardless, and the edge stamps TrackingEvent.consent
  from the cookie alone, never from the beacon body. Google hosts are mocked in e2e.

  Scenario: Accept analytics loads GTM and updates consent
    When a visitor with no consent cookie opens the home page
    And the visitor clicks "Chấp nhận tất cả" on the consent banner
    Then window.dataLayer holds a consent default with every signal denied followed by a consent update with analytics_storage granted
    And exactly 1 GTM script is injected
    And the consent banner is removed from the DOM
    And exactly 1 script element with id "GTM-E2E0001" in its src is in the DOM
    And the GTM script was served by the intercepted mock
    And no request reached a real Google host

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
