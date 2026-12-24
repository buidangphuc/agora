## MODIFIED Requirements

### Requirement: A buyer is notified of the payment reminder and the expiry cancel

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderPaymentReminder` event, titled "Đơn hàng sắp hết hạn thanh toán", linking to `/checkout/pay/{order_id}`, with a body naming the order id, the amount and `payment_due_at`. It SHALL create one for `buyer_id` when it consumes an `OrderCancelled` event whose `reason_code` is `CANCEL_REASON_PAYMENT_EXPIRED`, titled "Đơn hàng đã bị hủy do quá hạn thanh toán", linking to `/account/orders/{order_id}`. It SHALL create one for `buyer_id` when the `reason_code` is `CANCEL_REASON_SELLER_UNAVAILABLE`, titled "Đơn hàng đã bị hủy vì người bán không thể giao hàng", with the same link; the body SHALL mention the refund only when `previous_status` is `PAID`, and the text SHALL NOT say that the seller is banned. An `OrderCancelled` event with any other `reason_code` (including unspecified) SHALL create no notification. An event of this requirement with an empty `buyer_id` SHALL be skipped without a DLQ entry.

#### Scenario: Order work: A payment reminder notifies the buyer with a pay link
- **WHEN** an `OrderPaymentReminder` event for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng sắp hết hạn thanh toán" with link_url `/checkout/pay/{order_id}`
- **VERIFIED BY**: `notification` `internal/events` `TestPaymentReminderNotifiesBuyer`

#### Scenario: Order work: An expiry cancel notifies the buyer
- **WHEN** an `OrderCancelled` event with reason_code PAYMENT_EXPIRED for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng đã bị hủy do quá hạn thanh toán" with link_url `/account/orders/{order_id}`
- **VERIFIED BY**: `notification` `internal/events` `TestCancelExpiredNotifiesBuyer`

#### Scenario: Order work: A buyer's own cancel creates no notification
- **WHEN** an `OrderCancelled` event with reason_code CHANGED_MIND, and another with reason_code unspecified, are consumed
- **THEN** no notification is created for the buyer or the seller
- **VERIFIED BY**: `notification` `internal/events` `TestCancelOtherReasonCreatesNothing`

#### Scenario: Order work: A reminder without buyer_id is skipped
- **WHEN** an `OrderPaymentReminder` event with an empty buyer_id is consumed
- **THEN** no notification is created, the handler returns no error and nothing is sent to the DLQ
- **VERIFIED BY**: `notification` `internal/events` `TestPaymentReminderMissingBuyerSkipped`

#### Scenario: Order work: A reminder is created for the buyer only
- **WHEN** an `OrderPaymentReminder` event for buyer "B1" and seller "S1"'s order is consumed
- **THEN** no notification exists for seller "S1" and none for any other buyer
- **VERIFIED BY**: `notification` `internal/events` `TestPaymentReminderNotifiesBuyer`

#### Scenario: Order work: An unpaid order reminds and then expires its buyer end to end
- **WHEN** a buyer places an online-pay order and does not pay it while the e2e overlay's shortened payment timers elapse
- **THEN** the buyer's `ListNotifications` returns one payment-reminder notification linking to `/checkout/pay/{order_id}`, and later one expiry-cancel notification for the same order
- **VERIFIED BY**: e2e `features/notification/order_work.feature` "Order work: An unpaid order reminds and then expires its buyer end to end"

#### Scenario: Seller ban: The buyer is told that the seller cannot deliver
- **WHEN** `OrderCancelled` with `CANCEL_REASON_SELLER_UNAVAILABLE` is delivered twice, from `PAID` and in another case from `PENDING`
- **THEN** the buyer has exactly one notification that names the order and links to `/account/orders/{order_id}`, and the seller has none
- **AND** only the text of the paid order mentions the refund, and neither text mentions the ban
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestCancelOfAnUnavailableSellersOrderNotifiesTheBuyer`
