@analytics @seller
Feature: Seller analytics are readable only by their owner or an admin
  GetSellerFunnel, GetRevenueBreakdown and GetDemandForecast are enforced in
  analytics from the gateway-forwarded principal: a user principal may read
  only its own seller_id, an admin may read any seller, anonymous callers are
  rejected. The gateway stays a plain forwarder.

  Scenario: A seller cannot read another seller's revenue
    Given a signed-in seller
    And another seller exists
    When the seller requests GetRevenueBreakdown for the other seller's id
    Then the analytics gateway call returns 403 and no revenue figures
