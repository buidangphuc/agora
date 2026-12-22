@promo
Feature: A buyer lists only their own vouchers and public reads never expose user-bound ones
  ListMyVouchers is routed for any signed-in principal, the public list excludes user-bound
  vouchers, and HasCompletedOrder stays internal.

  Scenario: A signed-in buyer sees only their own vouchers
    Given "alice" registered through the gateway with no referral code and holds a voucher
    And "bob" registered through the gateway with no referral code and holds a voucher
    When "alice" lists her vouchers through the gateway
    Then the list has exactly one voucher and it is owned by "alice"
    And no listed voucher belongs to "bob"
