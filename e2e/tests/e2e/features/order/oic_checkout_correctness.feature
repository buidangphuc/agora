@order
Feature: Checkout is all-or-nothing, per-attempt and idempotent on the client's key
  The order checkout reserves every seller group's stock before creating any order,
  gives each attempt its own reservations and honours the Idempotency-Key the gateway forwards.
  (port-order-inventory-correctness / order-checkout-correctness, storefront requirement excluded)

  Scenario: One seller out of stock fails the whole two-seller checkout
    Given a seller "sa" who owns a listing "LA" with stock 5
    And a seller "sb" who owns a listing "LB" with stock 3
    And a buyer "b1"
    And "b1" has 1 of "LA" in the cart
    And "b1" has 4 of "LB" in the cart
    When "b1" checks out
    Then the call fails with "resource_exhausted"
    And "b1" has 0 orders
    And the stock of "LA" is back to 5
    And the cart of "b1" still holds 2 items
