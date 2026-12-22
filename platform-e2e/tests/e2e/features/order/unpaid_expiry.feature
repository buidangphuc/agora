@order
Feature: An unpaid online-pay order is reminded, then expires and releases its stock
  team-order stamps a payment deadline on every online-pay order, reminds the buyer once
  before it, and cancels the order with reason PAYMENT_EXPIRED once it passes, releasing
  stock through the cancel path. COD orders have no deadline. A buyer's cancel stores the
  buyer's reason and cannot carry a system reason. (order-unpaid-expiry, e2e overlay:
  deadline 45s, reminder 30s before, sweep every 2s)

  Scenario: Order expiry: Order unpaid past its deadline is cancelled and its stock released
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    When "b1" places a MOCK_MOMO order for 3 of "L"
    Then the stock of "L" is 7
    And the order is still Pending
    When the payment deadline passes without payment
    Then the order is Cancelled with cancel reason "CANCEL_REASON_PAYMENT_EXPIRED"
    And the stock of "L" is 10
    And exactly one OrderCancelled is published for the order with previous status Pending and reason "CANCEL_REASON_PAYMENT_EXPIRED"
