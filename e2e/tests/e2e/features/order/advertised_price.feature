@order @promo
Feature: A buyer is charged the price advertised to them
  order prices a cart line at the active flash price, refuses a checkout whose price changed
  (failed_precondition "price changed") after re-pricing the cart, holds and commits flash stock
  while the order is placed, and returns the units when the order is cancelled. Everything goes
  through the gateway; campaigns are seeded as the owning seller and a sale ends by moving its
  ends_at into the past, so no scenario flips shared feature flags.
  (openspec change order-advertised-price, initiative q5-advertised-price; scenario names echo the
  spec titles, the unit-level scenarios are not-testable entries in contexts/ordering/order/FEATURES.yaml)

  Scenario: Advertised price: Cancelled placed order returns flash units end to end
    Given a seller's listing priced 500000 with stock 20
    And an active flash campaign on the listing with sale price 350000 and stock cap 2
    And a buyer "b1" with a saved address and 2 of the listing in the cart
    And a buyer "b2" with a saved address and 2 of the listing in the cart
    When "b1" places the order
    Then the campaign's stock_sold is 2 higher
    When "b1" cancels the order
    Then the campaign's stock_sold decreases by 2 and the flash stock remaining is 2
    When "b2" places the order
    Then the order of "b2" has item unit price 350000
