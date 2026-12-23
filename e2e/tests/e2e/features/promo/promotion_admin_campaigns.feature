@promo
Feature: Admin lists, cancels and edits flash-sale campaigns, and creates them safely (promotion-admin-campaigns)
  An admin sees every campaign with its derived status, cancels a campaign without losing sold or
  held units, edits a scheduled one, and creates campaigns with server-side validation and an
  idempotency key. Scenario names equal the spec scenario titles of
  openspec/changes/promotion-admin-campaigns. Every refusal is paired with a positive control
  (the same admin succeeds on a valid call) so it cannot pass vacuously.

  Scenario: Cancel stops new holds, keeps existing holds and sold
    Given the seeded admin for the campaign admin checks
    And a seller with a published listing for the campaign admin checks
    And an active campaign on the listing with stock cap 10
    And 2 units of the campaign are sold and 1 unit is held
    And the listing reads an active flash sale
    When the admin cancels the campaign successfully
    Then the listing reads no active flash sale
    When a buyer tries to reserve 1 unit of the campaign
    And the held unit is committed
    Then the new reserve is refused with reason "not_active"
    And the commit of the held unit succeeds
    And the campaign shows status "CAMPAIGN_STATUS_CANCELLED" and stock_sold 3

  @admin
  Scenario: Filter and cancel from the list
    Given the seeded admin for the campaign admin checks
    And a seller with a published listing for the campaign admin checks
    And an active campaign on the listing
    And an admin is signed in the admin app for the campaign checks
    And the admin has opened the campaign list screen
    When the admin picks the filter "active" and confirms cancel on the campaign row
    Then the row shows status cancelled
    And the active filter no longer lists the campaign
    And the stored campaign is "CAMPAIGN_STATUS_CANCELLED"
