@notification @order
Feature: Order lifecycle events reach the right user's notification feed
  notification turns the order lifecycle events into in-app notifications: a seller is told of a new
  online order when it is paid, exactly once. (notification-order-work, initiative
  q10-order-lifecycle) A seller who misses the ship-by date is reminded once, and the buyer is told
  about a shipment only what is known. (order-visibility-fixes; e2e overlay: SHIP_BY_AFTER=60s)

  Scenario: Order work: A paid online order reaches the seller feed once end to end
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    When "b1" places a MOCK_MOMO order for 1 of "L"
    Then "sa" has no "Đơn hàng mới" notification linking to "/seller/orders/{order_id}"
    When "b1" pays the order
    Then "sa" has exactly one "Đơn hàng mới" notification linking to "/seller/orders/{order_id}"

  Scenario: Order work: A late seller is reminded once and ships without a tracking code
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    When "b1" places a COD order for 1 of "L"
    Then "sa" has no "Đơn hàng đã quá hạn gửi" notification linking to "/seller/orders/{order_id}"
    When the ship-by date of the order passes
    Then "sa" has exactly one "Đơn hàng đã quá hạn gửi" notification linking to "/seller/orders/{order_id}"
    When "sa" ships the order without a tracking code
    Then "b1" has exactly one "Đơn hàng đã được giao cho đơn vị vận chuyển" notification linking to "/account/orders/{order_id}"
    And that notification does not mention a tracking code
