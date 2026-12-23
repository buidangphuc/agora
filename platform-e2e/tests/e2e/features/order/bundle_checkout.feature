@order @buyer @seller
Feature: A buyer adds a seller bundle to the cart and pays its combo price
  team-order adds one tagged cart line per bundle listing with the discount allocated pro rata,
  drops the bundle when a line is changed, and at checkout prices a valid bundle at its combo
  price or refuses it with the price-changed error. Everything goes through the gateway; bundles
  and listings are seeded through the real API (stored-before-the-rules bundles are inserted into
  team-domain's table because CreateBundle refuses them now).
  (openspec change order-bundle-checkout, initiative seller-centre; the migration idempotency
  scenario is a not-testable entry in contexts/ordering/order/FEATURES.yaml)

  Scenario: Adding a bundle creates one tagged line per listing
    Given a seller with a published bundle of listings priced 100000 and 50000 at bundle price 120000
    And a buyer with a saved address
    When the buyer adds the bundle to the cart with quantity 1
    Then the buyer's cart holds 2 lines tagged with the bundle
    And the bundle line discounts are 20000 and 10000
    And the cart bundle discount total is 30000 and the subtotal is 120000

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

  Scenario: A bundle that became invalid is untagged before payment
    Given a seller with a published bundle of listings priced 100000 and 50000 at bundle price 120000
    And a buyer with a saved address
    And the buyer has the bundle in the cart with quantity 1
    When the second listing of the bundle is unpublished
    And the buyer previews the checkout
    Then the checkout is refused with failed_precondition "price changed"
    And the cart lines of the bundle are plain at regular prices
    And the stock of both listings is unchanged
