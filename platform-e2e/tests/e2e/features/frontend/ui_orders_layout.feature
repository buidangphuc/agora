@buyer @order
Feature: Buyer order screens - images, layout shift, responsive layout, tokens and server boundaries
  OpenSpec change ui-phase-orders. Server markup is read over HTTP with the buyer's session;
  layout shift comes from the browser's layout-shift entries.

  Scenario: The detail does not jump when the timeline resolves
    Given a d2 buyer has a single shipped order
    Then the cumulative layout shift of the detail is 0

  Scenario: Mobile layout at 375px
    Given a d2 buyer has a single pending order
    When the d2 buyer opens the order list and the detail at 375 by 812
    Then there is no horizontal page scroll, the tab bar scrolls inside its own container and the action buttons are full width
    And the detail at 375px has no horizontal scroll, full width actions and a vertical stepper
    When the d2 buyer opens the order detail at 1280 by 800
    Then the stepper is horizontal, the items show as table columns and the content is at most 960px wide
