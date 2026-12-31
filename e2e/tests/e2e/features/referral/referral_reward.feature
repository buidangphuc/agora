@order
Feature: Referral attribution and pending rewards
  An invited signup is attributed asynchronously, the invitee's first completed order creates
  a pending reward, and an order returned in full voids it once it can no longer be returned.

  Background:
    Given a seller with a stocked listing for referral orders
    And an inviter "alice" with a referral code

  Scenario: A return before release voids the reward and the next order qualifies
    Given "bob" registered through the gateway with the code of "alice"
    And "bob" completed an order
    And "alice" shows pending_xu 10000 and released_xu 0
    When "bob" returns that whole order, the shop refunds it in cash and "bob" confirms the cash
    Then "alice" shows pending_xu 0 and released_xu 0
    And "alice" lists no reward
    When "bob" completes an order
    Then "alice" shows pending_xu 10000 and released_xu 0
    And "alice" lists exactly one PENDING reward of 10000 xu
