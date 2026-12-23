@promo @ads
Feature: Sponsored clicks charge the campaign budget
  A click on a served slot charges the campaign's bid once per impression token and a campaign
  that can no longer afford its bid stops being served.

  Scenario: Click and budget burn end to end
    Given an ads seller with a published listing in a fresh category
    And the seller has an ACTIVE ad campaign with bid 800 and budget 5000 on that listing
    And a buyer is served a sponsored slot for that listing in that category
    Then the slots contain that listing with a non-empty impression token
    And the slots expose only the listing id, the campaign id and the impression token
    And the seller's campaign reads impressions 1 and spent 0
    When the buyer records a click for the served token
    Then the click is charged and names the listing
    When the buyer records a click for the served token
    Then the click is not charged and names the listing
    And the seller's campaign reads spent 800 and clicks 1 with status "AD_CAMPAIGN_STATUS_ACTIVE"
    When an anonymous caller lists the sponsored slots for placement "home" with limit 4
    Then the slots hold 1 to 4 entries that expose only the listing id, the campaign id and a non-empty impression token
