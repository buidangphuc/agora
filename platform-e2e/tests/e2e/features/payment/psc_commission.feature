@fintech
Feature: Settlement books a commission against the seller and refunds return it
  team-payment books one COMMISSION entry per settled order (5% of items subtotal minus shop
  voucher, rounded half up, shipping and platform voucher outside the base), credits the platform
  voucher to the seller on top of the paid amount, returns the commission in proportion to each
  refund, holds a sale net of its commission, and reports gross, commission and net through
  GetOrderSettlement. The stack quotes a 35000 shipping fee, so credits are compared with the
  order's own total; commissions and reversals are the spec's figures.
  (payment-settlement-commission)

  Scenario: A paid order books 5% on subtotal minus shop voucher
    Given a shop "A" selling a listing priced 300000
    And the seller of shop "A" is the settling seller
    And a shop voucher "VA" of shop "A" worth 20000 off
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies shop voucher "VA" to shop "A"
    When "b1" places the order with the same selection
    And "b1" pays the first placed order online and the seller is credited
    Then the seller's ORDER_SETTLEMENT entry is the order's total amount plus its platform discount
    And exactly 1 COMMISSION entry of -14000 references the credited payment
    And the seller's balance is the order's credit minus 14000
    When the seller calls GetOrderSettlement for the order
    Then the call succeeds
    And the settlement reports commission 14000, commission reversed 0, refund deducted 0 and rate 500 bps
    And the settlement credited amount is the order's total amount plus its platform discount
    And the settlement net equals the seller's balance growth

  Scenario: A 40% partial refund returns 40% of the commission
    Given a shop "A" selling a listing priced 300000
    And the seller of shop "A" is the settling seller
    And a shop voucher "VA" of shop "A" worth 20000 off
    And a buyer "b1" in "Đà Nẵng" with 1 of each shop's listing in the cart
    And "b1" applies shop voucher "VA" to shop "A"
    And "b1" places the order with the same selection
    And "b1" pays the first placed order online and the seller is credited
    When the seller refunds 126000 of the payment with a fresh refund id
    Then within the settle window the seller has exactly 1 REFUND_DEDUCTION entry of -126000
    And within the settle window the seller has exactly 1 COMMISSION_REVERSAL entry of 5600
    When the seller calls GetOrderSettlement for the order
    Then the settlement reports commission 14000, commission reversed 5600, refund deducted 126000 and rate 500 bps
    And the settlement net equals the seller's balance growth
