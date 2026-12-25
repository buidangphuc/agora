@buyer
Feature: Payment outcome is a Result page
  OpenSpec change ui-phase-cart-checkout, /checkout/pay/[id], and checkout-provider-redirect. Mock provider only: no real
  payment data is entered.

  Scenario: Successful payment shows the success Result
    Given a d2 buyer has an order awaiting mock payment
    When the buyer opens the d2 payment page for the order
    And the buyer goes on to the mock provider
    And the buyer presses "Thanh toán thành công" while the payment server is slow
    Then both simulator buttons are disabled while pending
    And a success result links to the order list and the order status becomes PAID

  Scenario: Saga compensation is explained
    Given a d2 buyer has an order awaiting mock payment
    When the payment step of the order is forced to fail
    And the buyer opens the d2 payment page for the order
    Then the page explains that stock was released and the order was cancelled
