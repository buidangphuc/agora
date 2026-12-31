@notification @order
Feature: Order lifecycle events reach the right user's notification feed
  notification turns the order lifecycle events into in-app notifications: a seller is told of a new
  online order when it is paid, exactly once. (notification-order-work, initiative
  q10-order-lifecycle) The buyer is told about a shipment only what is known. (order-visibility-fixes)

  Scenario: Order work: A paid online order reaches the seller feed once end to end
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    When "b1" places a MOCK_MOMO order for 1 of "L"
    Then "sa" has no "Đơn hàng mới" notification linking to "/seller/orders/{order_id}"
    When "b1" pays the order
    Then "sa" has exactly one "Đơn hàng mới" notification linking to "/seller/orders/{order_id}"

  Scenario: Order work: A shipped order reaches the buyer feed once with its parcel code
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    When "b1" places a COD order for 1 of "L"
    When "sa" ships the order
    Then "b1" has exactly one shipped notice with the parcel code of the order
