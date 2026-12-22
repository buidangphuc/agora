@order
Feature: Multishop checkout quotes and places every shop group
  PreviewCheckout quotes one group per shop, shop and platform vouchers discount the right
  groups, and CreateOrder places each order at the quoted figures.
  (change order-multishop-checkout, initiative q11-checkout-coherence)

  Scenario: Multishop checkout: Two shops are quoted per group, not as one total
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    When "b1" previews the checkout
    Then the preview holds 2 groups each with items subtotal 300000, shipping fee 35000 and no free shipping
    And the preview total amount is 670000
    When an anonymous visitor previews the checkout
    Then the anonymous preview is rejected as "unauthenticated"

  Scenario: Multishop checkout: Each shop voucher discounts its own group
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a shop voucher "VA" of shop "A" worth 10 percent off
    And a shop voucher "VB" of shop "B" worth 50000 off
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies shop voucher "VA" to shop "A"
    And "b1" applies shop voucher "VB" to shop "B"
    When "b1" previews the checkout
    And "b1" places the order with the same selection
    Then the group of shop "A" has shop discount 30000 and the group of shop "B" has 50000
    And the placed order of shop "A" stores voucher "VA" with discount 30000
    And the placed order of shop "B" stores voucher "VB" with discount 50000
    And the preview total amount equals the sum of the 2 placed orders' total amount

  Scenario: Multishop checkout: Platform voucher is split and stored per order
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a platform voucher "PV" worth 60000 off with min spend 0
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies platform voucher "PV"
    When "b1" places the order with the same selection
    Then each of the 2 placed orders has platform discount 30000, voucher "PV", total amount 305000 and one shared non-empty checkout id
    And the 2 placed orders carry one shared non-empty checkout id
    And GetOrder returns that checkout id for each placed order

  Scenario: Multishop checkout: Cancelling one order keeps the platform voucher and sibling prices
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a platform voucher "PV" worth 60000 off with min spend 0
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies platform voucher "PV"
    When "b1" places the order with the same selection
    And "b1" cancels the first placed order
    Then the first placed order is cancelled
    And the platform voucher hold of the checkout is still held
    And the second placed order keeps total amount 305000 and platform discount 30000
