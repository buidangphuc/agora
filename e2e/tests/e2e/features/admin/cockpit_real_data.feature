@observability @admin
Feature: Only holders of insight.view read the cockpit, and its order figures come from real paid orders
  GET /api/admin/metrics requires `insight.view` (401 without a token, 403 without
  it, before any upstream call) and /admin/cockpit checks the session server-side.
  For its holders, total_orders_24h / total_revenue_24h / recent_orders come from
  analytics order_facts (fed by order.events), never from a constant.

  @needsBuyer @needsSeller
  Scenario: A paid order shows up in the 24h figures
    Given an admin is logged in
    And the 24h order figures are noted
    When a buyer places and pays an order of 2 x 150000 VND
    Then within 30 seconds total_orders_24h has increased by at least 1
    And total_revenue_24h has increased by at least 300000
    And the recent orders include that order with a total of 300000
