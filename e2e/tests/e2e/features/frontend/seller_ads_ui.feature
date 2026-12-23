@seller @promo @ads
Feature: The seller ads page lists and manages campaigns from the service (seller-ads-ui)
  OpenSpec change seller-ads-ui. Campaigns, buyer clicks and pauses go through the real gateway
  (SponsoredService); the browser is signed in as the seller and reads /seller/ads. No route is
  fulfilled. Scenario names echo the spec scenarios.

  Scenario: Spend and counters come from the service
    Given an ads seller with a published listing in a fresh category
    And the seller has an ACTIVE ad campaign with bid 1000 and budget 50000 on that listing
    When the seller opens the ads page in the seller app
    And the seller reloads the ads page
    Then the ads table shows exactly 1 campaign row
    And the campaign row shows "₫1.000" bid, "₫50.000" budget, "₫0" spent, "₫50.000" remaining, 0 impressions, 0 clicks and "Đang chạy"
    Given a buyer is served a sponsored slot for that listing in that category
    When the buyer records a click for the served token
    Then the click is charged and names the listing
    When the seller opens the ads page in the seller app
    Then the campaign row shows "₫1.000" spent, "₫49.000" remaining, 1 click and at least 1 impression

  Scenario: Pause an active campaign
    Given an ads seller with a published listing in a fresh category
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
