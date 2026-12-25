@buyer
Feature: Account screens
  The account and auth screens (ui-phase-account) share a URL-driven settings shell and hold
  view state in the URL. The full stack is needed (a logged-in buyer backed by the gateway).

  Scenario: Menu navigation is a real navigation
    Given a signed-in buyer on the account security page
    When the buyer opens "Giới thiệu" from the account menu
    Then the browser is on "/account/referral"
    And the account menu marks "Giới thiệu" as the current page
    When the buyer goes back in the browser
    Then the account menu marks "Bảo mật" as the current page
