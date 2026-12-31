## MODIFIED Requirements

### Requirement: A buyer is notified of the payment reminder and the expiry cancel

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderPaymentReminder` event, titled "Đơn hàng sắp hết hạn thanh toán", linking to `/checkout/pay/{order_id}`, with a body naming the order id, the amount and `payment_due_at`. It SHALL create one for `buyer_id` when it consumes an `UndoDecided` of kind CANCEL whose `cancel_reason` is `CANCEL_REASON_PAYMENT_EXPIRED`, titled "Đơn hàng đã bị hủy do quá hạn thanh toán", linking to `/account/orders/{order_id}`. It SHALL create one for `buyer_id` when the `cancel_reason` is `CANCEL_REASON_SELLER_UNAVAILABLE`, titled "Đơn hàng đã bị hủy vì người bán không thể giao hàng", with the same link; the body SHALL name the money and the xu of the undo that go back, only when `sale_paid_at` is set and their sum is above 0, and the text SHALL NOT say that the seller is banned. An undo of kind CANCEL with any other `cancel_reason` (including unspecified) SHALL create no notification. An event of this requirement with an empty `buyer_id` SHALL be skipped without a DLQ entry.

#### Scenario: Order work: A payment reminder notifies the buyer with a pay link
- **WHEN** an `OrderPaymentReminder` event for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng sắp hết hạn thanh toán" with link_url `/checkout/pay/{order_id}`
- **VERIFIED BY**: `notification` `internal/events` `TestPaymentReminderNotifiesBuyer`

#### Scenario: Order work: An expiry cancel notifies the buyer
- **WHEN** an `UndoDecided` of kind CANCEL with cancel_reason PAYMENT_EXPIRED for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng đã bị hủy do quá hạn thanh toán" with link_url `/account/orders/{order_id}`
- **VERIFIED BY**: `notification` `internal/events` `TestCancelExpiredNotifiesBuyer`

#### Scenario: Order work: A buyer's own cancel creates no notification
- **WHEN** an `UndoDecided` of kind CANCEL with cancel_reason CHANGED_MIND, and another with an unspecified one, are consumed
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
- **VERIFIED BY**: `contexts/ordering/order/internal/order/lifecycle_test.go` `TestExpiryEmitsOrderCancelledWithExpiryReason`; `contexts/ordering/order/internal/events/envelope_test.go` `TestPaymentReminderEnvelopeMatchesContract`; `contexts/ordering/order/internal/events/undo_test.go`; `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepEmitsOnePaymentReminderInsideTheConfiguredWindow`; `contexts/messaging/notification/internal/events/order_test.go` `TestPaymentReminderNotifiesBuyer`, `TestCancelExpiredNotifiesBuyer`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: Seller ban: The buyer is told that the seller cannot deliver
- **WHEN** the undo of a cancel with `CANCEL_REASON_SELLER_UNAVAILABLE` is delivered twice, for a paid order and in another case for an unpaid one
- **THEN** the buyer has exactly one notification that names the order and links to `/account/orders/{order_id}`, and the seller has none
- **AND** only the text of the paid order mentions the refund, and neither text mentions the ban
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestCancelOfAnUnavailableSellersOrderNotifiesTheBuyer`

#### Scenario: Goodwill: The cancel notice names what is left
- **WHEN** 20000 of a paid order of 392000 dong and 37000 xu was given back and the order is then cancelled because its seller is banned
- **THEN** the notice names 373724 dong and 35276 xu, not the amounts of the whole order
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestTheCancelNoticeNamesWhatIsLeft`

### Requirement: A buyer is notified of completion and refund; a seller of a return request

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderCompleted` event, whatever its `completed_by`, titled "Đơn hàng đã hoàn tất", with a body that prompts a review and names the `return_window_ends_at` date, linking to `/account/orders/{order_id}`. It SHALL create one for `seller_id` when it consumes a `ReturnChanged` event with the status PENDING, titled "Yêu cầu trả hàng mới", linking to `/seller/orders/{order_id}?tab=returns`. It SHALL create one for `buyer_id` when it consumes an `UndoDecided` of kind RETURN with channel PROVIDER, titled "Yêu cầu trả hàng đã được chấp nhận hoàn", body naming the money and the xu of the undo, linking to `/account/orders/{order_id}`. An `UndoDecided` of kind RETURN with channel SELLER_CASH, a `ReturnChanged` with any other status and an `UndoProgressed` with any other state than SELLER_SAYS_PAID SHALL create no notification. No text SHALL say that money was refunded when it was only decided. It SHALL create one for `buyer_id` when it consumes an `UndoProgressed` event with the state SELLER_SAYS_PAID, titled "Người bán báo đã hoàn tiền", body "Người bán báo đã hoàn tiền cho đơn {order_id} ngoài hệ thống. Nếu chưa nhận được tiền, hãy báo trong 7 ngày", linking to `/account/orders/{order_id}?tab=returns`.

#### Scenario: Order work: A completed order prompts the buyer to review
- **WHEN** an `OrderCompleted` event with completed_by SYSTEM for buyer "B1" is consumed
- **THEN** buyer "B1" has exactly one notification titled "Đơn hàng đã hoàn tất" with link_url `/account/orders/{order_id}` and a body that contains the return window end date
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedNotifiesBuyer`

#### Scenario: Order work: Completion by the buyer or the seller notifies the buyer too
- **WHEN** `OrderCompleted` events with completed_by BUYER and completed_by SELLER (different orders) are consumed
- **THEN** the buyer has one "Đơn hàng đã hoàn tất" notification per order and the seller has none
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedAnyActorNotifiesBuyerOnly`

#### Scenario: Order work: A return request notifies the seller with the returns link
- **WHEN** a `ReturnChanged` event with the status PENDING for seller "S1" and order "O1" is consumed, and then one with APPROVED and one with REJECTED
- **THEN** seller "S1" has exactly one notification titled "Yêu cầu trả hàng mới" with link_url `/seller/orders/O1?tab=returns`
- **VERIFIED BY**: `notification` `internal/events` `TestAReturnRequestNotifiesTheSeller`

#### Scenario: Order work: A refunded return notifies the buyer
- **WHEN** an `UndoDecided` of a return for buyer "B1" is consumed whose claim asked for 300000 and which gives back 209249 dong and 19751 xu
- **THEN** buyer "B1" has exactly one notification titled "Yêu cầu trả hàng đã được chấp nhận hoàn" whose body names 209249 and 19751 and not 300000
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestADecidedReturnNamesWhatGoesBack`

#### Scenario: Order work: A decided cash return does not say that money comes
- **WHEN** an `UndoDecided` of a return with channel SELLER_CASH is consumed
- **THEN** no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestADecidedCashReturnNotifiesNobody`

#### Scenario: Order work: A redelivered return request does not notify twice
- **WHEN** the same `ReturnChanged` envelope with the status PENDING is delivered twice
- **THEN** the seller has exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestAReturnRequestNotifiesTheSellerOnce`

#### Scenario: Order work: A notification failure leaves the event unrecorded
- **WHEN** creating the notification fails with a database error while an `OrderCompleted` event is consumed, and the event is redelivered after the database recovers
- **THEN** the first call returns a non-permanent error and records nothing in the ledger, and the redelivery creates exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestOrderCompletedTransientFailureRetries`

#### Scenario: Order work: A return request reaches the seller feed end to end
- **WHEN** a buyer creates a return on a shipped order through the gateway
- **THEN** the seller's `ListNotifications` returns one "Yêu cầu trả hàng mới" notification whose link_url ends with `?tab=returns`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAReturnRequestNotifiesTheSeller`

#### Scenario: Order work: A completed order reaches the buyer feed end to end
- **WHEN** a buyer confirms receipt of a shipped order through `ConfirmReceipt`
- **THEN** the buyer's `ListNotifications` returns one "Đơn hàng đã hoàn tất" notification for that order, and another user's list does not contain it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestConfirmReceipt_ConcurrentConfirmsEmitOneOrderCompleted`; `contexts/ordering/order/internal/events/envelope_test.go` `TestCompletedEnvelopeMatchesContract`; `contexts/messaging/notification/internal/events/order_test.go` `TestOrderCompletedNotifiesBuyer`, `TestOrderCompletedAnyActorNotifiesBuyerOnly`; `contexts/messaging/notification/internal/events/scenarios_test.go` `TestEventsNeverCreateRowsForOtherUsers`, `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: COD claims: The buyer hears of a settlement outside
- **WHEN** an `UndoProgressed` event with the state SELLER_SAYS_PAID for buyer "B1" and order "O1" is delivered twice, and one with CASH_DONE follows
- **THEN** buyer "B1" has exactly one notification, which names the 7 days and links to the returns of the order
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAReportedCashAsksTheBuyerOnce`

## ADDED Requirements

### Requirement: The parties are notified of a goodwill refund

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `UndoDecided` of kind GOODWILL, naming the order and the money and the xu of the undo. When the money is 0 it SHALL be titled "Đơn hàng được chấp nhận hoàn xu" on either channel and link to `/account/orders/{order_id}`. With channel PROVIDER and money above 0 it SHALL be titled "Đơn hàng được chấp nhận hoàn tiền" and link to `/account/orders/{order_id}`. With channel SELLER_CASH and money above 0 it SHALL be titled "Người bán cần trả bạn tiền mặt", say from when the buyer can complain, and link to `/account/orders/{order_id}?tab=returns`; when staff made the refund, the seller SHALL get one too, titled "Bạn cần trả tiền mặt cho người mua" and linking to `/seller/orders/{order_id}?tab=returns`. All notifications of one event SHALL be written in one transaction with its duplicate mark. An event without the id of a reader SHALL be acknowledged without a notification for him.

#### Scenario: Direct refund: The buyer hears of the refund once
- **WHEN** a goodwill refund of 18276 VND and 1724 xu through the provider for buyer "B1" and order "O1" is delivered twice
- **THEN** buyer "B1" has exactly one notification, whose body names the order, 18276 VND and 1724 xu and does not say that the money arrived
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAGoodwillRefundNotifiesTheBuyerOnce`

#### Scenario: Direct refund: A refund of xu alone promises no money
- **WHEN** a goodwill refund of 0 VND and 50000 xu through the provider is consumed
- **THEN** the title says that xu are given back and does not name money
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/xu_refund_text_test.go` `TestTheRefundMessagesNameMoneyAndXu`

#### Scenario: Direct refund: A refund without a buyer notifies nobody
- **WHEN** a goodwill refund without a buyer id is consumed
- **THEN** it is acknowledged and no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAGoodwillRefundWithoutABuyerNotifiesNobody`

#### Scenario: Goodwill: Both parties hear of cash that staff decided
- **WHEN** a goodwill refund with channel SELLER_CASH is consumed, once with the actor STAFF and once with the actor SELLER
- **THEN** the buyer has one notification for each that names the seller as the one who owes the cash, and the seller has one for the first only
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestACashGoodwillNotifiesWhoOwesAndWhoWaits`

#### Scenario: Goodwill: A failed write leaves no notice of the pair
- **WHEN** creating the second of the two notifications fails and the event is delivered again
- **THEN** the first delivery stored none and is retried, and in the end each party has one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestThePairOfNoticesIsWrittenTogether`

## REMOVED Requirements

### Requirement: A buyer is notified of a direct refund

**Reason**: `notification` no longer reads `OrderRefundRecorded`; a goodwill refund arrives as `UndoDecided`, with cash parties too.

**Migration**: "The parties are notified of a goodwill refund" of this capability.
