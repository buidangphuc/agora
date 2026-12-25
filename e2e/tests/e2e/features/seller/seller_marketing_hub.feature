@seller @promo
Feature: Seller marketing hub (seller-marketing-hub)
  A seller manages shop vouchers of their own shop on /seller/marketing and never touches another
  seller's. Scenario names equal the spec scenario titles of
  openspec/changes/archive/2026-11-17-seller-marketing-hub.

  Scenario: Valid voucher is created and listed
    Given a seller is signed in the seller app
    And the seller is on the seller centre
    When the seller clicks "Marketing" in the seller navigation
    Then the browser is on the marketing hub
    And the "Voucher của shop" tab is selected
    When the seller submits a new voucher with PERCENT 10, quota 100 and a window starting tomorrow
    Then a row for the new voucher with label Sắp diễn ra appears in the list
    And the seller's stored vouchers hold exactly one shop-scope voucher with that code and quota 100

  Scenario: Another seller's voucher id is denied
    Given a seller is signed in the seller app
    And another seller owns a shop voucher
    When the seller deactivates the other seller's voucher id through the gateway
    Then the gateway answers "permission_denied"
    And the other seller's voucher is still active
