@buyer
Feature: Invite link, referral cookie, register attribution and xu rewards (frontend-referral-invite)
  A buyer shares an invite link from /account/referral. /s/<shortCode> keeps utm_*, a referral link
  sets the agora_ref cookie and lands on /register?ref=, register sends the code from the field or
  the cookie, and the referral page shows pending and released xu with reward statuses.
  Attribution is observed through the inviter's invited_count and the reward status through the
  gateway reads the page itself renders.

  Scenario: S1 Buyer copies the invite link
    Given a signed-in inviter with a referral code and clipboard access
    When the buyer opens the referral page and taps "Chia sẻ link mời"
    Then the toast "Đã sao chép link mời." is shown
    And the clipboard holds the site origin followed by "/s/" and a short code
    And that short code resolves to a referral link for the buyer's code with utm_source "referral" and utm_medium "invite"

  Scenario: S10 Register with ?ref
    Given an inviter with a referral code
    When a visitor registers on the register page opened with the inviter's code as ref
    Then the visitor lands on the home page
    And the inviter's invited count rises by 1

  Scenario: S24 Redeem accepted
    Given an inviter with a referral code
    And a signed-in buyer on a referral page with no earlier redeem
    When the buyer redeems the inviter's code on the referral page
    Then the redeem success toast "Đã ghi nhận mã giới thiệu." is shown and the redeem field is empty
    And the inviter's invited count rises by 1
