@buyer @promo
Feature: The PDP and checkout show the server's shipping and price figures
  The PDP "Vận chuyển" row names only the reader's own city, and a price change at checkout is
  explained and recoverable at the server's figures. Everything is seeded through the gateway;
  a sale ends by moving its ends_at into the past (never the shared Flipt kill switch).
  (openspec change frontend-advertised-price, initiative q5-advertised-price; scenario names echo
  the spec titles, the unit-level scenarios are not-testable entries in apps/buyer/FEATURES.yaml)

  Scenario: Advertised price: PDP never exposes another buyer's city
    Given an advertised-price listing priced 400000
    And an advertised-price buyer "hn" with the default address city "Hà Nội"
    And an advertised-price buyer "dn" with the default address city "Đà Nẵng"
    When "hn" opens the advertised-price listing page
    Then the shipping row names the city "Hà Nội" and not the city "Đà Nẵng"
    When "dn" opens the advertised-price listing page
    Then the shipping row names the city "Đà Nẵng" and not the city "Hà Nội"
    When an anonymous visitor opens the advertised-price listing page
    Then the shipping row names no city

  Scenario: Advertised price: the buyer sees the new total and places again
    Given an advertised-price buyer in "Hà Nội" has a cart with one flash-priced item regular 400000 and sale 350000
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the flash campaign of the cart item is switched off
    And the buyer places the order in the browser
    Then the buyer has no orders
    And the checkout alert shows the price-changed message
    And the summary total is the subtotal 400000 plus the server shipping fee
    When the buyer places the order in the browser
    Then the buyer ends up with exactly one order whose total_amount is the shown total
