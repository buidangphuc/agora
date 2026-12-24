@buyer
Feature: Cart and checkout UI
  As a buyer
  I want a cart grouped by shop and a guided, double-submit-safe checkout
  So that I can review and pay for my order with confidence

  # Extends buyer/cart_management.feature (quantity, clear), buyer/purchase.feature
  # (reach checkout), journeys/buyer_full_funnel_journey.feature (voucher redemption), payment/mock_pay.feature
  # and order/saga_compensation.feature; none of their scenarios is repeated here.

  Scenario: Rapid double click creates one order
    Given a promotion buyer has a qualifying cart and a saved address
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the buyer double-clicks the place order button
    Then exactly one order exists for the buyer

  Scenario: Out-of-stock failure shows a recoverable error
    Given a promotion buyer has a qualifying cart and a saved address
    And another buyer exhausts the listing stock
    When the buyer opens the checkout page
    And the buyer goes to the "confirm" checkout step
    And the buyer places the order in the browser
    Then an error alert with retry and back-to-cart actions is shown
    And the place order button is enabled again and did not move
    And the cart still holds the same item

  @needsListing @needsOrder
  Scenario: Successful mock payment shows a success result
    Given a buyer has an order awaiting mock payment
    When the buyer opens the payment page for the order
    And the buyer presses "Thanh toán thành công" on the payment page
    Then a success result links to the order list and to continue shopping

  @needsListing @needsOrder
  Scenario: Failed mock payment shows an error result with recovery
    Given a buyer has an order awaiting mock payment
    When the buyer opens the payment page for the order
    And the buyer presses "Thanh toán thất bại" on the payment page
    Then an error result offers retry and change of payment method

  Scenario: Mobile cart fits the viewport
    Given a promotion buyer has a qualifying cart and a saved address
    When the buyer opens the cart at 375px width
    Then the cart has no horizontal overflow and the quantity control and buy button are visible
