@promo
Feature: One xu account for check-ins and referral rewards
  promotion books the daily check-in and every ReferralRewardReleased event in one account.
  (change xu-one-account)

  Scenario: XU-10 Check-in and reward are one balance
    Given a buyer "alice" without xu
    When "alice" checks in
    And a released referral reward of 10000 xu for "alice" is published twice
    Then "alice" has 10200 xu, a streak of 1 and an expiry date 12 months ahead
    When "alice" checks in
    Then "alice" has 10200 xu, a streak of 1 and an expiry date 12 months ahead
    And the xu history of "alice" shows a check-in of 200 and a referral reward of 10000
