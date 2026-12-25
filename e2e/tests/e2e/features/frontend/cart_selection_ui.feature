@buyer @cart_selection
Feature: Cart selection in the buyer UI
  OpenSpec change frontend-cart-selection (initiative q11-checkout-coherence). The buyer ticks
  cart lines and checks out only those. Shops, listings, buyers and carts are seeded through the
  gateway; the placed orders and the remaining cart are read back from the gateway.

  Scenario: Cart selection: checking out some lines leaves the others in the cart
    Given a cs buyer has 3 cart lines, two from shop A and one from shop B
    When the cs buyer opens the cart
    And the cs buyer ticks only the line "A1"
    Then the cs buy action links to the checkout of the lines "A1"
    When the cs buyer follows the buy action and places the order
    Then the cs buyer has exactly 1 order and it holds only the line "A1"
    And the cs cart afterwards lists the lines "A2, B1" only
