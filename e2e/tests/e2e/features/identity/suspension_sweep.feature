@admin @seller @slow @overlay_account_deletion
Feature: An expired suspension ends without a login
  Short-interval stack: compose/account-deletion.override.yaml on identity (SESSION_SWEEP_INTERVAL=2s)
  (change phone-email-login).

  Scenario: Login enforcement: A suspended seller is back after the sweep without a login
    Given a seller with a public listing
    When the admin suspends that seller for a few seconds
    Then the listing of that seller is hidden from visitors
    And the listing is public again although the seller did not log in
