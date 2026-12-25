@buyer
Feature: Account and auth screens - measured layout
  ui-phase-account: layout shift and page width as a real browser measures them. Needs the full
  stack (a signed-in buyer backed by the gateway).

  Scenario: Skeleton matches the content
    Given a signed-in buyer
    When the buyer loads "/account/security" over a throttled network
    Then the measured layout shift of the page is 0

  Scenario: No horizontal scroll on mobile
    Given a signed-in buyer
    And a voucher has been seeded via the gateway
    When each account and auth route and the vouchers page is rendered at 375px wide
    Then none of them is wider than 375px and none has content that scrolls sideways
