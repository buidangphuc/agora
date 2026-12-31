@admin @fintech
Feature: Finance team
  A group of staff with the finance permissions decides on payouts and refunds payments, and another
  team cannot (change finance-rights). Every account, group, order and payout is made by the scenario.

  # @destructive: waits the return window out. Serial lane only.
  @destructive
  Scenario: Finance team: Rejects a payout
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" whose money the seller can withdraw
    And the seller is verified through the KYC RPCs
    And the seller has requested a payout of 100000
    And a payout team member and a voucher team member created through the gateway
    When the payout team member rejects the payout on the payout page with the reason "Sai số tài khoản"
    Then the payout of the seller is rejected
    And audit names the payout team member for the decision of the payout
    And the payout page says "Không có quyền" to the voucher member
    And the voucher member's ListPayouts and ResolvePayout calls answer HTTP 403

  Scenario: Finance team: Refunds a part of a payment
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" pays a new order of "L"
    And a payment team member with payment.view and payment.refund created through the gateway
    When the payment team member looks up the paid order and refunds 100000 with the reason "Hàng lỗi"
    Then the payment page lists the goodwill refund of the order after a reload
    And the buyer reads the payment as partially refunded by 100000
    And audit names the payment team member for the refund of 100000
