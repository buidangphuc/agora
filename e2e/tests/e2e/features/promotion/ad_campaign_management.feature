@promo @ads
Feature: Sellers manage their ad campaigns through the gateway
  A seller lists, pauses and resumes their own sponsored campaigns; resuming needs the remaining
  budget to cover the bid and no seller can touch another seller's campaign.

  Scenario: Seller pauses a campaign through the gateway
    Given an ads seller with a published listing in a fresh category
    And the seller has an ACTIVE ad campaign with bid 800 and budget 5000 on that listing
    When the seller lists their campaigns in a new request
    Then the seller's listed campaign reads status "AD_CAMPAIGN_STATUS_ACTIVE" and spent 0
    When the seller pauses the campaign
    Then the campaign call succeeds with status "AD_CAMPAIGN_STATUS_PAUSED"
    And the seller's listed campaign reads status "AD_CAMPAIGN_STATUS_PAUSED" and spent 0
    When a buyer lists the sponsored slots for placement "search" in that category with limit 4
    Then the slots do not contain that listing
    When the seller resumes the campaign
    Then the campaign call succeeds with status "AD_CAMPAIGN_STATUS_ACTIVE"
    And the seller's listed campaign reads status "AD_CAMPAIGN_STATUS_ACTIVE" and spent 0
    When a buyer lists the sponsored slots for placement "search" in that category with limit 4
    Then the slots contain that listing with a non-empty impression token
