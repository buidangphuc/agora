@promo
Feature: Sellers list and stop their own flash-sale campaigns and shop vouchers (promotion-seller-self-service)
  A seller sees only the campaigns and shop vouchers of their own shop, cancels a SCHEDULED
  campaign and deactivates a shop voucher without being an admin, and none of it is audited.
  Scenario names equal the spec scenario titles of openspec/changes/archive/2026-11-17-promotion-seller-self-service.
  Every refusal is paired with a positive control so it cannot pass vacuously.

  Scenario: Seller sees only their own campaigns with status
    Given the self-service sellers A and B, each with a published listing
    And seller A has one scheduled and one active campaign and seller B has one campaign
    When seller A lists their own campaigns
    Then the list holds exactly A's scheduled and active campaigns with seller id A, their statuses and stock figures
    And the list holds none of seller B's campaigns

  Scenario: Seller deactivates their voucher
    Given the self-service sellers A and B, each with a published listing
    And the seeded admin for the self-service checks
    And seller A has an active, a deactivated and an expired shop voucher
    And a self-service buyer
    And the buyer can preview the active voucher of seller A
    When seller A deactivates their active shop voucher
    Then the voucher response shows active false and a deactivated_at
    And the buyer previewing the voucher gets valid false
