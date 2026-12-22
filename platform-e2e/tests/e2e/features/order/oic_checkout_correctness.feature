@order
Feature: Checkout is all-or-nothing, per-attempt and idempotent on the client's key
  The team-order checkout reserves every seller group's stock before creating any order,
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

  Scenario: A two-seller checkout places one order per seller
    Given a seller "sa" who owns a listing "LA" with stock 5
    And a seller "sb" who owns a listing "LB" with stock 5
    And a buyer "b1"
    And "b1" has 2 of "LA" in the cart
    And "b1" has 1 of "LB" in the cart
    When "b1" checks out
    Then 2 Pending orders are returned, one per seller "sa" and "sb"
    And the stock of "LA" is 3
    And the stock of "LB" is 4
    And the cart of "b1" is empty

  Scenario: The same idempotency key returns the same orders
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has 2 of "L" in the cart
    When "b1" checks out twice with the idempotency key "k1"
    Then both calls return the same order ids
    And "b1" has exactly one new order
    And the stock of "L" is 8
