@buyer @checkout_coherence
Feature: Checkout coherence in the buyer UI
  OpenSpec change frontend-checkout-coherence (initiative q11-checkout-coherence). The placed
  orders add up to the figures the buyer saw, and every online-pay order of a checkout can be
  paid. Shops, vouchers, addresses and carts are seeded through the gateway; the expected
  discount is read from the real PreviewCheckout.

  Scenario: Checkout coherence: the shown totals equal the placed orders
    Given a cc buyer in "Đà Nẵng" has one item of each price 300000 from two shops
    And shop A has a cc shop voucher and shop B has a cc shop voucher
    And a cc platform voucher exists
    When the cc buyer opens the "payment" step with both shop vouchers and the platform voucher
    And the cc buyer goes on to the "confirm" step
    Then the cc summary discount is the server preview discount
    When the cc buyer places the order
    Then the cc buyer has 2 orders whose total amounts sum to the summary total shown before placing
    And the cc placed orders discounts sum to the summary discount shown

  Scenario: Checkout coherence: both orders of a two-shop checkout are payable
    Given a cc buyer in "Đà Nẵng" has one item of each price 300000 from two shops
    When the cc buyer places the order paying with MoMo
    Then the cc browser lands on the pay page of one of the two orders
    When the cc buyer pays successfully on the pay page
    Then the cc success state links to "Thanh toán đơn tiếp theo"
    When the cc buyer follows "Thanh toán đơn tiếp theo"
    Then the cc browser lands on the pay page of the other order
    When the cc buyer pays successfully on the pay page
    Then both cc orders reach status PAID with exactly one payment transaction each
