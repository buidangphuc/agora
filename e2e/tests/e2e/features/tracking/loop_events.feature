@tracking @analytics
Feature: The shop reports activation and loop events once, after the server accepted the action
  Registering emits one TrackingEvent on analytics.events and one GA4 dataLayer entry, after the
  redirect that follows the server's success (frontend-loop-events).

  Scenario: Loop events: registering emits one sign_up event with the new principal
    Given the browser records tracking beacons
    When a visitor registers a new buyer account on the register page and lands on the home page
    Then exactly 1 "sign_up" event is on analytics.events for the principal within 10 seconds
    And the event property "method" equals "password"
    And window.dataLayer holds exactly 1 "sign_up" entry with method "password"
