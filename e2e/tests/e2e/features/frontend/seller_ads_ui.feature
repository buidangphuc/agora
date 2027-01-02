@seller @promo @ads
Feature: The seller ads page lists and manages campaigns from the service (seller-ads-ui)
  OpenSpec change seller-ads-ui. Campaigns, sponsored slots and pauses go through the real gateway
  (SponsoredService); the browser is signed in as the seller and reads /seller/ads. No route is
  fulfilled. Scenario names echo the spec scenarios.

  Scenario: Pause an active campaign
    Given an ads seller with a published listing in a seeded category
    And the seller has an ACTIVE ad campaign with bid 1000 and budget 50000 on that listing
    And a buyer is served a sponsored slot for that listing in that category
    When the seller opens the ads page in the seller app
    And the seller activates "Tạm dừng" on the campaign row
    Then the campaign row shows the status "Tạm dừng" and the button "Tiếp tục"
    When the seller reloads the ads page
    Then the campaign row shows the status "Tạm dừng" and the button "Tiếp tục"
    When a buyer lists the sponsored slots for placement "search" in that category with limit 4
    Then the slots do not contain that listing
    When the seller activates "Tiếp tục" on the campaign row
    Then the campaign row shows the status "Đang chạy" and the button "Tạm dừng"
    When the seller reloads the ads page
    Then the campaign row shows the status "Đang chạy" and the button "Tạm dừng"
    And the seller's listed campaign reads status "AD_CAMPAIGN_STATUS_ACTIVE" and spent 0
