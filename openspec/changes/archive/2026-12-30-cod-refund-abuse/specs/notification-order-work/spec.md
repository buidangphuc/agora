## MODIFIED Requirements

### Requirement: A buyer is notified of completion and refund; a seller of a return request

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderCompleted` event, whatever its `completed_by`, titled "Đơn hàng đã hoàn tất", with a body that prompts a review and names the `return_window_ends_at` date, linking to `/account/orders/{order_id}`. It SHALL create one for `seller_id` when it consumes a `ReturnRequested` event, titled "Yêu cầu trả hàng mới", linking to `/seller/orders/{order_id}?tab=returns`. It SHALL create one for `buyer_id` when it consumes a `ReturnRefunded` event, titled "Yêu cầu trả hàng đã được hoàn tiền", body naming `refund_amount`, linking to `/account/orders/{order_id}`. It SHALL create one for `buyer_id` when it consumes a `ReturnSettledOutside` event, titled "Người bán báo đã hoàn tiền", body "Người bán báo đã hoàn tiền cho đơn {order_id} ngoài hệ thống. Nếu chưa nhận được tiền, hãy báo trong 7 ngày", linking to `/account/orders/{order_id}?tab=returns`.

#### Scenario: Order work: A completed order prompts the buyer to review
- **WHEN** an `OrderCompleted` event with completed_by SYSTEM for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng đã hoàn tất" with link_url `/account/orders/{order_id}` and a body that contains the return window end date
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedNotifiesBuyer`

#### Scenario: Order work: Completion by the buyer or the seller notifies the buyer too
- **WHEN** `OrderCompleted` events with completed_by BUYER and completed_by SELLER (different orders) are consumed
- **THEN** the buyer has one "Đơn hàng đã hoàn tất" notification per order and the seller has none
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedAnyActorNotifiesBuyerOnly`

#### Scenario: Order work: A return request notifies the seller with the returns link
- **WHEN** a `ReturnRequested` event for seller "S1" and order "O1" is consumed
- **THEN** seller "S1" has exactly one notification titled "Yêu cầu trả hàng mới" with link_url `/seller/orders/O1?tab=returns`
- **VERIFIED BY**: `notification` `internal/events` `TestReturnRequestedNotifiesSeller`

#### Scenario: Order work: A refunded return notifies the buyer
- **WHEN** a `ReturnRefunded` event with refund_amount 120000 for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Yêu cầu trả hàng đã được hoàn tiền" whose body contains 120000
- **VERIFIED BY**: `notification` `internal/events` `TestReturnRefundedNotifiesBuyer`

#### Scenario: Order work: A redelivered return request does not notify twice
- **WHEN** the same `ReturnRequested` envelope is delivered twice
- **THEN** the seller has exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestReturnRequestedRedeliveryNotifiesOnce`

#### Scenario: Order work: A notification failure leaves the event unrecorded
- **WHEN** creating the notification fails with a database error while an `OrderCompleted` event is consumed, and the event is redelivered after the database recovers
- **THEN** the first call returns a non-permanent error and records nothing in the ledger, and the redelivery creates exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedTransientFailureRetries`

#### Scenario: Order work: A return request reaches the seller feed end to end
- **WHEN** a buyer creates a return on a shipped order through the gateway
- **THEN** the seller's `ListNotifications` returns one "Yêu cầu trả hàng mới" notification whose link_url ends with `?tab=returns`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestReturnRequestedNotifiesSeller`

#### Scenario: Order work: A completed order reaches the buyer feed end to end
- **WHEN** a buyer confirms receipt of a shipped order through `ConfirmReceipt`
- **THEN** the buyer's `ListNotifications` returns one "Đơn hàng đã hoàn tất" notification for that order, and another user's list does not contain it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestConfirmReceipt_ConcurrentConfirmsEmitOneOrderCompleted`; `contexts/ordering/order/internal/events/envelope_test.go` `TestCompletedEnvelopeMatchesContract`; `contexts/messaging/notification/internal/events/order_test.go` `TestOrderCompletedNotifiesBuyer`, `TestOrderCompletedAnyActorNotifiesBuyerOnly`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestEventsNeverCreateRowsForOtherUsers`, `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: COD claims: The buyer hears of a settlement outside
- **WHEN** a `ReturnSettledOutside` event for buyer "B1" and order "O1" is delivered twice
- **THEN** buyer "B1" has exactly one notification, which names the 7 days and links to the returns of the order
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestReturnSettledOutsideAsksTheBuyerOnce`
