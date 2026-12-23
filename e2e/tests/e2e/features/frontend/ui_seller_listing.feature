@seller
Feature: Seller listings - delete Modal and the validated listing studio
  OpenSpec change ui-phase-seller. A slow server is simulated in the browser by delaying the
  Next server-action POST; failures are provoked by real stack state changes.

  Scenario: Create succeeds and the listing appears in the seller's list
    Given a d2 seller has 0 published listings
    When the d2 seller opens the new listing studio
    And the d2 seller creates a listing with valid data
    Then a success state offers a list link and the new listing appears on the seller list
