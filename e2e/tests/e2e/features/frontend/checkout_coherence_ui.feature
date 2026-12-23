@buyer @checkout_coherence
Feature: Checkout coherence in the buyer UI
  OpenSpec change frontend-checkout-coherence (initiative q11-checkout-coherence). Checkout shows
  one group per shop with the server's figures, vouchers are entered per scope, the delivery date
  comes from the server, an order is placed only at the address the buyer saw, and every
  online-pay order of a checkout can be paid. Shops, vouchers, addresses and carts are seeded
  through the gateway; the expected figures are read from the real PreviewCheckout.

  Scenario: Checkout coherence: the shown totals equal the placed orders
    Given a cc buyer in "Đà Nẵng" has one item of each price 300000 from two shops
    When the cc buyer opens checkout at the "confirm" step
    Then the cc summary total shown is the server preview total
    And the cc confirm page shows the per-group shipping fee 35000 twice
    When the cc buyer places the order
    Then the cc buyer has 2 orders whose total amounts sum to the summary total shown before placing
    Given a cc buyer in "Đà Nẵng" has one item of each price 300000 from two shops
    And shop A has a cc shop voucher and shop B has a cc shop voucher
    And a cc platform voucher exists
    When the cc buyer opens the "payment" step with both shop vouchers and the platform voucher
    And the cc buyer goes on to the "confirm" step
    Then the cc summary discount is the server preview discount
    When the cc buyer places the order
    Then each placed cc order discount equals its group's shop discount plus platform share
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
    Given a cc buyer in "Đà Nẵng" has one item of each price 300000 from two shops
    When the cc buyer places the order paying cash on delivery
    Then the cc buyer has 2 orders and none has a payment transaction
