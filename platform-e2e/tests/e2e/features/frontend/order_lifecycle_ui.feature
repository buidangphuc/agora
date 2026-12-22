@order @lifecycle_ui
Feature: Order lifecycle in the buyer and seller UI
  OpenSpec change frontend-order-lifecycle (initiative q10-order-lifecycle). The UI shows the
  server's lifecycle decisions: cancel with a reason code, pay again before the deadline,
  confirm receipt, return inside the window, the seller's ship-by deadline and the lifecycle
  notification links. Orders are seeded through the gateway by real, distinct users; timer
  scenarios run with compose/order-inventory.override.yaml (payment deadline 45s, reminder
  30s before, auto-complete 12s, return window 20s, ship-by 60s, sweep 2s) and are polled.

  Scenario: Order lifecycle: the buyer cancels a paid order with a reason
    Given a lifecycle buyer has a paid online order
    When the lifecycle buyer opens the order detail
    And the lifecycle buyer cancels it choosing the reason "Sản phẩm bị lỗi / hư hỏng"
    Then the lifecycle order detail shows the status "Đã hủy"
    And the lifecycle order reads back cancel reason "CANCEL_REASON_DAMAGED"

  Scenario: Order lifecycle: a failed payment can be retried from the order list
    Given a lifecycle buyer has an online order whose payment failed
    When the lifecycle buyer opens the order list
    And the lifecycle buyer presses "Thanh toán lại" on the order
    Then the lifecycle pay page offers the payment simulator
    When the lifecycle buyer pays successfully on the pay page
    And the lifecycle buyer opens the order list
    Then the lifecycle order list shows the status "Đã thanh toán"
    And the lifecycle order reads back status "ORDER_STATUS_PAID"

  @lifecycle_timers @slow
  Scenario: Order lifecycle: an unpaid order expires and the pay page says so
    Given a lifecycle buyer has an online order awaiting payment
    And the lifecycle pay page offers the payment simulator before the deadline
    When the lifecycle payment deadline passes without payment
    And the lifecycle buyer opens the order list
    Then the lifecycle order list shows the status "Đã hủy"
    When the lifecycle buyer opens the pay page of the order
    Then the lifecycle pay page shows "Đơn hàng đã hết hạn thanh toán" and no payment buttons
    And the lifecycle order reads back cancel reason "CANCEL_REASON_PAYMENT_EXPIRED"

  Scenario: Order lifecycle: the buyer confirms receipt and the review prompt opens
    Given a lifecycle buyer has a paid online order
    And the lifecycle seller ships the order
    When the lifecycle buyer opens the order detail
    And the lifecycle buyer confirms receipt of the order
    Then the lifecycle order detail shows the status "Đã hoàn thành"
    And the lifecycle order detail offers the "Đánh giá" button
    And the lifecycle order reads back status "ORDER_STATUS_COMPLETED" with a completion time

  Scenario: Order lifecycle: the new-order notification opens the seller order
    Given a lifecycle seller is signed in with a new order placed by a buyer
    When the lifecycle seller opens the notifications page
    And the lifecycle seller follows the "Đơn hàng mới" notification
    Then the lifecycle seller lands on the seller order page of that order with status 200
