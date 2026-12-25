## ADDED Requirements

### Requirement: A buyer is notified of a direct refund

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderRefundRecorded` event, titled "Đơn hàng đã được hoàn tiền", body "Đơn {order_id} đã được
hoàn {refund_amount} {currency}", linking to `/account/orders/{order_id}`. It SHALL do so for a cancelled order too.

#### Scenario: Direct refund: The buyer hears of the refund once
- **WHEN** an `OrderRefundRecorded` of 200000 VND for buyer "B1" and order "O1" is delivered twice
- **THEN** buyer "B1" has exactly one notification, whose body names the order and 200000 VND
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestDirectRefundNotifiesTheBuyerOnce`

#### Scenario: Direct refund: A refund without a buyer notifies nobody
- **WHEN** an `OrderRefundRecorded` without a buyer id is consumed
- **THEN** it is acknowledged and no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestDirectRefundWithoutABuyerNotifiesNobody`
