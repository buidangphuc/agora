@buyer
Feature: A buyer pays with xu at the checkout
  The switch "Dùng xu" takes every xu that fits, and an order of 0 dong needs no payment.
  (change checkout-xu-ui)

  Scenario: CXU-17 A buyer pays with xu in the browser and cancels
    Given a signed-in buyer with 900000 xu, a first purchase and an item of 200000 dong in the cart
    When the buyer opens the payment step and turns on "Dùng xu"
    Then the checkout asks for no payment method and the total is 0
    When the buyer places the xu order
    Then the browser lands on that order, which becomes paid without a payment page
    When the buyer cancels the xu order in the browser
    Then the buyer has 900000 xu again
