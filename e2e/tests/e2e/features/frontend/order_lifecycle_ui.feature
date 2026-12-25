@order @lifecycle_ui
Feature: Order lifecycle in the buyer UI
  OpenSpec change frontend-order-lifecycle (initiative q10-order-lifecycle). The buyer pays again
  before the deadline after a failed payment. Orders are seeded through the gateway by real,
  distinct users; the payment deadline is the one of compose/standing.yaml (45s).

  Scenario: Order lifecycle: a failed payment can be retried from the order list
    Given a lifecycle buyer has an online order whose payment failed
    When the lifecycle buyer opens the order list
    And the lifecycle buyer presses "Thanh toán lại" on the order
    Then the lifecycle pay page offers to pay the order again
    When the lifecycle buyer pays successfully at the mock provider
    And the lifecycle buyer opens the order list
    Then the lifecycle order list shows the status "Đã thanh toán"
    And the lifecycle order reads back status "ORDER_STATUS_PAID"
