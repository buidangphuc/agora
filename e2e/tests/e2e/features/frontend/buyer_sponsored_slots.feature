@buyer @ads
Feature: Only a signed-in buyer's click on a sponsored slot costs money, once a day
  Search page 1 and the home feed show up to two "Tài trợ" slots from the real
  SponsoredService; a click never blocks navigation. The click of a guest is free, and a signed-in
  buyer costs one bid per campaign and day.
  Campaigns are created through the real CreateAdCampaign API and spent is read back through
  ListMyAdCampaigns; nothing is faked in the browser.
  (openspec changes buyer-sponsored-slots and ad-click-billing; the unit-level scenarios are
  not-testable entries in apps/buyer/FEATURES.yaml)

  Scenario: Click charges the campaign once and opens the listing
    Given a sponsored-slot seller with a sponsored listing and an organic listing in a seeded category
    And the seller has an ACTIVE sponsored-slot campaign with bid 1000 and budget 5000
    And both listings are searchable in that category
    When a guest opens the search page of that category
    Then the browser sent no click beacon
    And the sponsored-slot campaign still reads spent 0
    When the visitor clicks the sponsored slot
    Then the browser lands on the sponsored listing page
    And the sponsored-slot campaign reads 1 free click and spent 0
    When a signed-in buyer opens the search page of that category
    And the visitor clicks the sponsored slot
    Then the browser lands on the sponsored listing page
    And the sponsored-slot campaign reads spent 1000 once the click is recorded
    When the same buyer opens the search page of that category again
    And the visitor clicks the sponsored slot
    Then the browser lands on the sponsored listing page
    And the sponsored-slot campaign reads 2 free clicks and spent 1000
