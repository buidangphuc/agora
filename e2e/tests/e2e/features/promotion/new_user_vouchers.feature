@promo
Feature: Every new account receives exactly one new-user voucher
  promotion consumes UserRegistered and the referral verdicts and issues an invited
  voucher to the registered user, polled through ListMyVouchers every 500 ms.

  Scenario: Non-empty code waits for the verdict, then an attributed verdict issues the invited voucher
    Given the referral events topic is being observed for new-user vouchers
    And an inviter "inviter" with a referral code for new-user vouchers
    When "alice" registers through the gateway with the code of "inviter"
    Then ReferralAttributed for "alice" is observed within 10 seconds
    And "alice" owns exactly one new-user voucher with discount 30000 within 10 seconds
