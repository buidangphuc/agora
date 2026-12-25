@order
Feature: Xu pay a part of a checkout
  Xu are held before the orders exist, split over the orders to the last one, and come back when an
  order ends unpaid.
  (change checkout-xu-hold)

  Scenario: XUH-10 Three shops share 10001 xu and only the cancelled one gives back
    Given a buyer "alice" with 20000 xu
    And three shops with items of 33333, 33333 and 33334 dong in the cart of "alice"
    When "alice" checks out online with 10001 xu
    Then the three orders carry 10001 xu together and each adds up
    And "alice" is left with 9999 xu
    When "alice" cancels the first of these orders
    Then "alice" has back only the xu of that order
    When "alice" cancels the other two orders
    Then "alice" is left with 20000 xu
