@tracking @analytics
Feature: The shop reports activation and loop events once, after the server accepted the action
  Registering sends one beacon that analytics counts for the new user and one GA4 dataLayer entry, after the
  redirect that follows the server's success (frontend-loop-events).

  Scenario: Loop events: registering emits one sign_up event with the new principal
    Given the browser records tracking beacons
    When a visitor registers a new buyer account on the register page and lands on the home page
    Then the browser sends exactly 1 "sign_up" beacon with method "password"
    And the gateway gets the session of the new account with the beacons
    And the retention report counts a new user more
    And window.dataLayer holds exactly 1 "sign_up" entry with method "password"
