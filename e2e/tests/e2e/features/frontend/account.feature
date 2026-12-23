@buyer
Feature: Account screens
  The account and auth screens (ui-phase-account) share a URL-driven settings shell, hold view
  state in the URL and give inline, accessible feedback. They need the full stack (a logged-in
  buyer backed by the gateway), so these scenarios run against the e2e docker stack.

  Scenario: Menu navigation is a real navigation
    Given a signed-in buyer on the account security page
    When the buyer opens "Giới thiệu" from the account menu
    Then the browser is on "/account/referral"
    And the account menu marks "Giới thiệu" as the current page
    When the buyer goes back in the browser
    Then the account menu marks "Bảo mật" as the current page

  Scenario: Menu collapses on mobile
    Given a signed-in buyer on the account security page
    When the viewport is 375 pixels wide
    Then the account menu sits above the page content
    And the page content does not scroll sideways
    And the whole document does not scroll sideways
