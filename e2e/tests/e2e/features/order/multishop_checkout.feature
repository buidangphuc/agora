@order
Feature: Multishop checkout quotes and places every shop group
  PreviewCheckout quotes one group per shop, shop and platform vouchers discount the right
  groups, and CreateOrder places each order at the quoted figures.
  (change order-multishop-checkout, initiative q11-checkout-coherence)

  Scenario: Multishop checkout: Cancelling one order keeps the platform voucher and sibling prices
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a platform voucher "PV" worth 60000 off with a quota of 1
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And a buyer "b2" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies platform voucher "PV"
    And "b2" applies platform voucher "PV"
    When "b1" places the order with the same selection
    And "b1" cancels the first placed order
    Then the first placed order is cancelled
    And "b2" is refused the same selection because the voucher is used up
    And the second placed order keeps total amount 305000 and platform discount 30000

  Scenario: Multishop checkout: A used platform voucher comes back with the last cancel
    Given a shop "A" selling a listing priced 300000
    And a shop "B" selling a listing priced 300000
    And a platform voucher "PV" worth 60000 off with a quota of 1
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And a buyer "b2" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies platform voucher "PV"
    And "b2" applies platform voucher "PV"
    And "b1" pays online
    When "b1" places the order with the same selection
    And "b1" pays every placed order
    And "b1" cancels the first placed order
    Then "b2" is refused the same selection because the voucher is used up
    When "b1" cancels the second placed order
    Then "b2" can place the same selection
