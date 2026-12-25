@order @buyer @seller
Feature: A buyer adds a seller bundle to the cart and pays its combo price
  order adds one tagged cart line per bundle listing with the discount allocated pro rata,
  drops the bundle when a line is changed, and at checkout prices a valid bundle at its combo
  price or refuses it with the price-changed error. Everything goes through the gateway; bundles
  and listings are seeded through the real API (stored-before-the-rules bundles are inserted into
  listing's table because CreateBundle refuses them now).
  (openspec change order-bundle-checkout, initiative seller-centre; the migration idempotency
  scenario is a not-testable entry in contexts/ordering/order/FEATURES.yaml)

  Scenario: The order total reflects the bundle price
    Given a seller with a published bundle of listings priced 100000 and 50000 at bundle price 120000
    And a buyer with a saved address
    And the buyer has the bundle in the cart with quantity 1
    When the buyer previews the checkout
    And the buyer places the order
    Then the preview items subtotal is 120000
    And the order total is the bundle price 120000 plus its shipping fee
    When the seller reads the order
    Then every item of the order carries the bundle id and the discounts sum to 30000
