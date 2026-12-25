@buyer
Feature: Cart and checkout UI
  As a buyer
  I want a cart and a guided checkout whose layout holds in a real browser
  So that I can review and pay for my order with confidence

  Scenario: Out-of-stock failure shows a recoverable error
    Given a promotion buyer has a qualifying cart and a saved address
    And another buyer exhausts the listing stock
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the buyer places the order in the browser
    Then an error alert is shown
    And the place order button did not move

  Scenario: Mobile cart fits the viewport
    Given a promotion buyer has a qualifying cart and a saved address
    When the buyer opens the cart at 375px width
    Then the cart has no horizontal overflow and the quantity control and buy button are visible
