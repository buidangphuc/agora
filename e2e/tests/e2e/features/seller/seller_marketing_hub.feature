@seller @promo
Feature: Seller marketing hub (seller-marketing-hub)
  A seller manages shop vouchers and flash sales of their own shop on /seller/marketing and never
  sees or touches another seller's. Scenario names equal the spec scenario titles of
  openspec/changes/archive/2026-11-17-seller-marketing-hub. Every refusal is paired with a positive control.

  Scenario: Valid voucher is created and listed
    Given a seller is signed in the seller app
    And the seller is on the seller centre
    When the seller clicks "Marketing" in the seller navigation
    Then the browser is on the marketing hub
    And the "Voucher của shop" tab is selected
    When the seller submits a new voucher with PERCENT 10, quota 100 and a window starting tomorrow
    Then a row for the new voucher with label Sắp diễn ra appears in the list
    And the seller's stored vouchers hold exactly one shop-scope voucher with that code and quota 100

  Scenario: Voucher times typed in another time zone are Vietnam time
    Given a seller is signed in the seller app from a browser in "America/Los_Angeles"
    When the seller opens the marketing hub
    And the seller submits a new voucher that starts tomorrow at 08:00
    Then the row of the new voucher shows the typed start time
    And the seller's stored voucher starts at 08:00 Vietnam time of that day

  Scenario: Another seller's voucher id is denied
    Given a seller is signed in the seller app
    And another seller owns a shop voucher and a platform voucher exists
    And the seller owns an active shop voucher
    When the seller deactivates the other seller's voucher id through the gateway
    Then the gateway answers "permission_denied"
    And the other seller's voucher is still active
    When the seller opens the marketing hub
    Then the seller's own voucher row is shown
    And no row for the other seller's or the platform voucher is shown

  Scenario: Valid campaign is created and listed
    Given a seller is signed in the seller app
    And the seller owns a published listing
    When the seller opens the "Flash sale" tab of the marketing hub
    And the seller creates a flash sale for that listing with sale price 50000, cap 10 and a future window
    Then a campaign row for that listing with label Sắp diễn ra appears in the list
    And the seller's stored campaigns hold exactly one scheduled campaign for that listing with price 50000 and cap 10

  Scenario: Another seller's campaign id is denied
    Given a seller is signed in the seller app
    And another seller owns a scheduled campaign
    And the seller owns a scheduled campaign
    When the seller cancels the other seller's campaign id through the gateway
    Then the gateway answers "permission_denied"
    And the other seller's campaign is still scheduled
    When the seller opens the "Flash sale" tab of the marketing hub
    Then the seller's own campaign row is shown
    And no row for the other seller's campaign is shown
