@buyer
Feature: Checkout - placing an order is guarded against double submit
  OpenSpec change ui-phase-cart-checkout. A slow server is simulated in the browser by delaying
  the Next server-action POST; the order itself is created by the real stack (COD).

  Scenario: Enter key cannot bypass the guard
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the buyer places the order while the server is slow
    And the buyer presses Enter in the confirm form while the order is pending
    Then only one order action was sent and exactly one order exists

  Scenario: purchase fires once
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the buyer places the order with a double click
    Then no purchase event is in the dataLayer and tracking_events keeps one purchase row for the created order

  @destructive
  Scenario: Kill-switch shows an info Result
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the "checkout-enabled" flag is turned OFF for the d2 scenario
    And the buyer opens the checkout page directly
    Then the checkout page shows the unavailable Result with a back to cart button and no wizard
