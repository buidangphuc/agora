@buyer
Feature: Invite link, referral cookie, register attribution and xu rewards (frontend-referral-invite)
  A buyer shares an invite link from /account/referral. /s/<shortCode> keeps utm_*, a referral link
  sets the agora_ref cookie and lands on /register?ref=, register sends the code from the field or
  the cookie, and the referral page shows pending and released xu with reward statuses.
  Attribution is observed through the inviter's invited_count and the reward status through the
  gateway reads the page itself renders.

  Scenario: S10 Register with ?ref
    Given an inviter with a referral code
    When a visitor registers on the register page opened with the inviter's code as ref
    Then the visitor lands on the home page
    And the inviter's invited count rises by 1
