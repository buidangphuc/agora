@promo
Feature: Admin lists and cancels flash-sale campaigns (promotion-admin-campaigns)
  An admin filters the campaign list by its derived status and cancels a campaign from the list.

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
