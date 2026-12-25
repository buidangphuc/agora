@order @slow
Feature: Review of suspicious referral rewards
  A reward for an order in the inviter's own shop waits for an admin instead of being released
  (change referral-review). The return window of the standing stack is 20 seconds.

  Background:
    Given a seller with a stocked listing for referral orders
    And the referral events topic is being observed

  Scenario: An admin voids the reward of an order in the inviter's own shop
    Given the seller has a referral code
    And "bob" registered through the gateway with the code of "refseller"
    And "bob" completed an order
    When the return window of that order ends
    Then "refseller" lists a HELD reward after the sweep
    And the review queue shows that reward with the signal "SELF_SHOP"
    When an admin voids that reward with the note "Tu mua o shop minh"
    Then "refseller" shows pending_xu 0 and released_xu 0
    And "refseller" lists no reward
    And no released reward is published for "bob"
    And audit holds 1 referral.reward_resolve event for that reward
