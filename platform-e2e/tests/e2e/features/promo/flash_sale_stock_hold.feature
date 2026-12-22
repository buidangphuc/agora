@promo
Feature: The order service holds flash-sale stock without overselling
  ReserveFlashSaleStock, CommitFlashSaleStock and ReleaseFlashSaleStock are service-only
  RPCs of team-promotion (change promotion-flash-stock-hold). A hold takes units out of the
  live stock meter (GetFlashSaleStock), commit keeps them sold, release returns them (also
  after commit), a hold expires 15 minutes after reserve, and a user principal is refused.
  Campaigns are seeded through CreateCampaign, one listing per scenario so no two cases share stock.

  Scenario: The order service principal is served
    Given a flash campaign with stock cap 5 and sale price 499000
    When the service principal service-team-order with scope promotion.reserve reserves, commits and releases in turn
    Then every direct call returns ok
    Given the order service holds 2 units under reservation "sold"
    Then the stock meter shows 3 remaining of 5
    Given the order service commits reservation "sold"
    And the order service commits reservation "sold"
    Then the stock meter shows 3 remaining of 5
    Given the order service holds 2 units under reservation "active"
    Then the stock meter shows 1 remaining of 5
    Given the order service releases reservation "active"
    Then the stock meter shows 3 remaining of 5
