# notification-order-work Specification

## Purpose
`notification` tells buyers and sellers about order lifecycle work: new orders, payment reminders, expiry cancels, completion, refunds, returns and low stock.

## Requirements

### Requirement: A seller is notified once of a new order

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification titled "Đơn hàng mới" for the seller of an order, linking to `/seller/orders/{order_id}`, when it consumes an `OrderPlaced` event whose `payment_method` is `PAYMENT_METHOD_COD`, or an `OrderPaidEvent` event. An `OrderPlaced` event of any other payment method SHALL create no notification. The recipient SHALL be the event's `seller_id`; an event with an empty `seller_id` SHALL be skipped without a DLQ entry. The body SHALL name the order id, the value of the order (`total_amount + xu_amount`) and the `ship_by` date.

#### Scenario: Order work: A COD order notifies its seller at placement
- **WHEN** an `OrderPlaced` event with payment_method COD, seller "S1", total_amount 250000 and a ship_by is consumed
- **THEN** seller "S1" has exactly one notification titled "Đơn hàng mới" with link_url `/seller/orders/{order_id}` and a body containing 250000
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order work: An online order notifies its seller at payment
- **WHEN** an `OrderPaidEvent` with seller_id "S1" and a ship_by is consumed
- **THEN** seller "S1" has exactly one notification titled "Đơn hàng mới" with link_url `/seller/orders/{order_id}`
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPaidNotifiesSeller`

#### Scenario: Order work: Another seller receives no order notification
- **WHEN** an `OrderPlaced` COD event for seller "S1" is consumed
- **THEN** another seller "S2" has no notification, and the order's buyer has none
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedOtherSellerNotNotified`

#### Scenario: Order work: An online order is not notified at placement
- **WHEN** an `OrderPlaced` event with payment_method MOCK_MOMO is consumed
- **THEN** no notification is created for the seller or the buyer
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedOnlineCreatesNothing`

#### Scenario: Order work: A redelivered order event does not notify twice
- **WHEN** the same `OrderPaidEvent` envelope (same event_id) is delivered twice
- **THEN** the seller has exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPaidRedeliveryNotifiesOnce`

#### Scenario: Order work: A paid event without seller_id is skipped
- **WHEN** an `OrderPaidEvent` with an empty seller_id (published before the field existed) is consumed
- **THEN** no notification is created, the handler returns no error and nothing is sent to the DLQ
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPaidEvent_IsIgnoredWithoutSeller`

#### Scenario: Order work: A malformed order payload is a permanent error
- **WHEN** an `OrderPlaced` envelope whose payload cannot be unmarshalled is consumed
- **THEN** the handler returns `ErrPermanent` and no notification is created
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedMalformedIsPermanent`

#### Scenario: Order work: A seller disabling ORDER notifications receives none
- **WHEN** an `OrderPaidEvent` is consumed for a seller whose preferences set the ORDER type off
- **THEN** no notification is created for that seller
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPaidRespectsTypePreference`

#### Scenario: Order work: A COD order reaches the seller feed end to end
- **WHEN** a buyer places a COD order with a seller's listing through the gateway
- **THEN** the seller's `ListNotifications` returns one "Đơn hàng mới" notification whose link_url is `/seller/orders/{order_id}`, and the buyer's list has none for that order
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order work: A paid online order reaches the seller feed once end to end
- **WHEN** a buyer places an online-pay order and pays it through `ProcessMockPayment`
- **THEN** the seller's `ListNotifications` returns exactly one "Đơn hàng mới" notification for that order, and only after the payment, not at placement
- **VERIFIED BY**: e2e `features/notification/order_work.feature` "Order work: A paid online order reaches the seller feed once end to end"

#### Scenario: Order work: A new order names its value with xu
- **WHEN** a COD `OrderPlaced` with 60000 dong and 40000 xu, and an `OrderPaidEvent` with 0 dong and 100000 xu are consumed
- **THEN** the body of each notification names 100000 VND
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_text_test.go` `TestANewOrderNamesItsValueWithXu`

### Requirement: A buyer is notified of the payment reminder and the expiry cancel

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `buyer_id` when it consumes an `OrderPaymentReminder` event, titled "Đơn hàng sắp hết hạn thanh toán", linking to `/checkout/pay/{order_id}`, with a body naming the order id, the amount and `payment_due_at`. It SHALL create one for `buyer_id` when it consumes an `UndoDecided` of kind CANCEL whose `cancel_reason` is `CANCEL_REASON_PAYMENT_EXPIRED`, titled "Đơn hàng đã bị hủy do quá hạn thanh toán", linking to `/account/orders/{order_id}`. It SHALL create one for `buyer_id` when the `cancel_reason` is `CANCEL_REASON_SELLER_UNAVAILABLE`, titled "Đơn hàng đã bị hủy vì người bán không thể giao hàng", with the same link; the body SHALL name the money and the xu of the undo that go back, only when `sale_paid_at` is set and their sum is above 0, and the text SHALL NOT say that the seller is banned. An undo of kind CANCEL with any other `cancel_reason` (including unspecified) SHALL create no notification, except the four reasons of a delivery (`PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED`, `PICKUP_FAILED`), which "Both parties are told when a delivery ends the order" covers. An event of this requirement with an empty `buyer_id` SHALL be skipped without a DLQ entry.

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

### Requirement: A seller is notified once per downward crossing of the low-stock threshold

`notification` SHALL record `seller_id`, `title` and a `low` flag per listing in durable state: `ListingChanged` (not DELETED) SHALL upsert `seller_id` and `title`, and SHALL set `low` to `snapshot stock <= LOW_STOCK_THRESHOLD` on every snapshot, without notifying. `ListingChanged` with change_type DELETED SHALL delete the listing's state, without notifying. When it consumes `ListingStockChanged` for a listing with state, it SHALL compare `stock <= LOW_STOCK_THRESHOLD` (default 5) with `low`: on false to true it SHALL create one `NOTIFICATION_TYPE_SYSTEM` notification for the stored `seller_id`, with the code `NOTIFICATION_CODE_LISTING_LOW_STOCK_SELLER` and the params `listing_id`, `listing_title` and `stock`, linking to `/seller/{listing_id}/edit`, and then set `low`; on true to false it SHALL clear `low` without notifying. A `ListingStockChanged` for a listing with no state SHALL create no notification and store nothing. `low` SHALL be advanced only after the notification succeeded.

#### Scenario: Order work: Stock falling to the threshold notifies the seller once
- **WHEN** listing "L1" of seller "S1" is known with stock 8 and a `ListingStockChanged` with stock 5 is consumed
- **THEN** seller "S1" has exactly one low-stock notification with link_url `/seller/L1/edit`, and its params hold the listing title and the stock 5
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockCrossingNotifiesSeller`

#### Scenario: Order work: Stock staying at or below the threshold does not repeat
- **WHEN** after the crossing to 5, `ListingStockChanged` events with stock 4 and then 2 are consumed
- **THEN** the seller still has exactly one low-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockNoRepeatWhileLow`

#### Scenario: Order work: A fall after a rise above the threshold notifies again
- **WHEN** after the crossing, stock rises to 6 (event consumed) and then falls to 3 (event consumed)
- **THEN** the seller has exactly two low-stock notifications
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockRearmsAfterRiseAboveThreshold`

#### Scenario: Order work: Stock above the threshold creates nothing
- **WHEN** listing "L1" is known with stock 20 and `ListingStockChanged` events with stock 12 and 6 are consumed
- **THEN** no low-stock notification exists for the seller
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockAboveThresholdCreatesNothing`

#### Scenario: Order work: A listing seen first with low stock does not notify
- **WHEN** a `ListingChanged` snapshot of a new listing with stock 3 is consumed
- **THEN** no low-stock notification is created, and a later `ListingStockChanged` with stock 2 creates none either
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockSeedLowDoesNotNotify`

#### Scenario: Order work: A restock through a listing edit re-arms low stock
- **WHEN** listing "L1" crossed to stock 3 (`low` true, one notification), then a `ListingChanged` snapshot with stock 20 is consumed, then a `ListingStockChanged` with stock 4 is consumed
- **THEN** the `ListingChanged` creates no notification and clears `low`, and the seller has exactly two low-stock notifications
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockRearmsOnListingChangedRestock`

#### Scenario: Order work: A deleted listing drops its low-stock state
- **WHEN** a `ListingChanged` with change_type DELETED is consumed for known listing "L1", then a `ListingStockChanged` with stock 1 is consumed for "L1"
- **THEN** the state row for "L1" no longer exists, no notification is created and the handler returns no error for either event
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockDeletedListingDropsState`; `notification` `internal/store` `TestPostgresLowStockStoreDelete`

#### Scenario: Order work: A stock event for an unknown listing is ignored
- **WHEN** a `ListingStockChanged` with stock 1 is consumed for a listing with no stored state
- **THEN** no notification is created, no state row is stored and the handler returns no error
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockUnknownListingIgnored`

#### Scenario: Order work: A failed low-stock notification re-detects on redelivery
- **WHEN** creating the low-stock notification fails with a database error, and the event is redelivered after recovery
- **THEN** the first call returns a non-permanent error with `low` still false, and the redelivery creates exactly one notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockFailureRedetectsOnRedelivery`

#### Scenario: Order work: The notification goes to the listing's owner only
- **WHEN** seller "S1"'s listing "L1" crosses the threshold while another seller "S2" owns a listing "L2" above it
- **THEN** only seller "S1" has a low-stock notification and the other seller "S2" has none
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockOnlyOwnerNotified`

#### Scenario: Order work: The threshold is configurable
- **WHEN** the consumer is built with LOW_STOCK_THRESHOLD 10 and a known listing falls from 12 to 10
- **THEN** the seller has exactly one low-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockConfiguredThreshold`; `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: Order work: An invalid threshold value fails startup
- **WHEN** `LOW_STOCK_THRESHOLD` is set to "-1" or "abc"
- **THEN** config loading returns an error and the service does not start
- **VERIFIED BY**: `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: Order work: Low-stock state survives a restart
- **WHEN** a crossing was recorded (`low` true) and the consumer restarts with the Postgres store, then a `ListingStockChanged` with stock 4 is consumed
- **THEN** no second notification is created
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockStateSurvivesRestart`

#### Scenario: Order work: Selling stock down notifies the seller once end to end
- **WHEN** a seller's listing with stock 6 is bought down by a buyer's order of 2 units (stock 4) and then of 1 unit (stock 3)
- **THEN** the seller's `ListNotifications` returns exactly one low-stock notification for that listing
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_test.go` `TestLowStockNoRepeatWhileLow`, `contexts/messaging/notification/internal/events/listing_test.go` `TestLowStockCrossingNotifiesSeller`

### Requirement: Dates in order notifications are in Vietnam time

`notification` SHALL format `payment_due_at` (`HH:mm dd/MM/yyyy`) and `return_window_ends_at` (`dd/MM/yyyy`) in `Asia/Ho_Chi_Minh`, whatever the zone of the host, and SHALL embed the zone database in the binary.

#### Scenario: Order work: Payment and return deadlines are shown in Vietnam time
- **WHEN** an `OrderPaymentReminder` with `payment_due_at` 2026-01-01T18:30:00Z and an `OrderCompleted` with `return_window_ends_at` 2026-01-01T18:30:00Z are consumed
- **THEN** the reminder body contains `01:30 02/01/2026` and the completion body contains `02/01/2026`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderDatesAreShownInVietnamTime`

#### Scenario: Order work: The zone of the host is not used for a deadline
- **WHEN** an `OrderPaymentReminder` with `payment_due_at` 2026-01-01T18:30:00Z is consumed on a host in UTC-5
- **THEN** the reminder body does not contain `18:30`, `13:30` or `01/01/2026`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderDatesDoNotFollowTheHostZone`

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

### Requirement: A buyer and a seller follow the parcel

When `notification` consumes a `ParcelMoved` event of direction `PARCEL_DIRECTION_TO_BUYER` it SHALL store coded `NOTIFICATION_TYPE_ORDER` notices with `params.order_id` and `params.tracking_code`: for `OUT_FOR_DELIVERY` `PARCEL_OUT_FOR_DELIVERY_BUYER` to the buyer, for `DELIVERED` `PARCEL_DELIVERED_BUYER` to the buyer, for `DELIVERY_FAILED` `PARCEL_DELIVERY_FAILED_BUYER` to the buyer with `params.parcel_reason` (also when unspecified), and for `RETURNING` `PARCEL_RETURNING_BUYER` to the buyer and `PARCEL_RETURNING_SELLER` to the seller. The buyer link is `/account/orders/{order_id}` and the seller link `/seller/orders/{order_id}`. Any other state or direction SHALL store nothing. The notices of one event and its duplicate mark SHALL be one transaction, and a person who disabled `NOTIFICATION_TYPE_ORDER` SHALL get none. An event of a state above without an order id, a parcel code or the id of a reader SHALL be dead-lettered and store nothing.

#### Scenario: Order work: Each state of a parcel gives its notices
- **WHEN** a `ParcelMoved` to the buyer is consumed in any state
- **THEN** the codes, readers, parameters and links are those of the requirement, with no title and no body
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/parcel_test.go` `TestAParcelMoveGivesTheNoticesOfTheTable`

#### Scenario: Order work: A repeated parcel event notifies once
- **WHEN** the same `RETURNING` event is delivered twice
- **THEN** the buyer and the seller have one notice each
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/parcel_test.go` `TestARepeatedParcelMoveNotifiesOnce`

#### Scenario: Order work: A parcel to the shop notifies nobody
- **WHEN** a `ParcelMoved` of another direction is consumed
- **THEN** no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/parcel_test.go` `TestAParcelMoveGivesTheNoticesOfTheTable`

#### Scenario: Order work: A parcel event without an id is refused
- **WHEN** a `ParcelMoved` in a state of the table has no order id, parcel code or reader id
- **THEN** it is dead-lettered and no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/parcel_test.go` `TestAParcelMoveWithoutItsIdsIsPermanent`

### Requirement: Both parties are told when a delivery ends the order

When `notification` consumes an `UndoDecided` of kind CANCEL whose `cancel_reason` is `PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED` or `PICKUP_FAILED`, it SHALL store `ORDER_ENDED_BY_DELIVERY_BUYER` for the buyer and `ORDER_ENDED_BY_DELIVERY_SELLER` for the seller, both with `params.order_id` and `params.cancel_reason`. The notice of the buyer SHALL carry `params.amount` and `params.currency` only when `sale_paid_at` is set and the money is above 0, and `params.xu` only when the xu is above 0. The notice of the seller SHALL carry no amount. A reader without an id SHALL be skipped with a warning without a user id, and the other one SHALL still be told.

#### Scenario: Order work: A paid order ended by delivery tells both people
- **WHEN** a cancel by delivery of an order paid online is consumed
- **THEN** the buyer notice names the amount and the seller notice does not
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/cancel_delivery_test.go` `TestACancelByDeliveryTellsBothPeople`

#### Scenario: Order work: A COD order ended by delivery promises no money
- **WHEN** a cancel by delivery without `sale_paid_at` is consumed
- **THEN** neither notice carries an amount
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/cancel_delivery_test.go` `TestACancelByDeliveryTellsBothPeople`

#### Scenario: Order work: Xu of an order ended by delivery go back
- **WHEN** a cancel by delivery with xu above 0 is consumed, paid or not
- **THEN** the buyer notice carries `params.xu`
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/cancel_delivery_test.go` `TestACancelByDeliveryTellsBothPeople`

#### Scenario: Order work: A missing reader does not silence the other one
- **WHEN** a cancel by delivery without a buyer id is consumed
- **THEN** the seller is told, one warning without a user id is logged and nothing is dead-lettered
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/cancel_delivery_test.go` `TestACancelByDeliveryWithoutABuyerStillTellsTheSeller`

### Requirement: A late seller is reminded once of the shipment

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `seller_id` when it consumes an `OrderShipReminder` event, titled "Đơn hàng đã quá hạn gửi", with a body that names the order and the `ship_by` time in Vietnam time, linking to `/seller/orders/{order_id}`. An event without a `ship_by` SHALL name no date. An event with an empty `seller_id` SHALL be skipped without a DLQ entry. The buyer SHALL get no notification. `payment` and `analytics` SHALL skip the event.

#### Scenario: Order work: A late shipment notifies the seller only
- **WHEN** an `OrderShipReminder` event for order "O1" of seller "S1" is delivered twice
- **THEN** seller "S1" has exactly one notification titled "Đơn hàng đã quá hạn gửi" with link_url `/seller/orders/O1`, and nobody else has one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestShipReminderNotifiesTheSellerOnce`

#### Scenario: Order work: A late shipment shows its ship-by time in Vietnam time
- **WHEN** an `OrderShipReminder` with `ship_by` 2026-11-02T17:00:00Z is consumed, and another one without `ship_by`
- **THEN** the first body contains "00:00 03/11/2026" and the second contains no date
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_text_test.go` `TestAShipReminderNamesTheOrderAndItsShipByTime`

#### Scenario: Order work: A ship reminder without seller_id is skipped
- **WHEN** an `OrderShipReminder` event with an empty `seller_id` is consumed
- **THEN** no notification is created, the handler returns no error and one warning without a user id is logged
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_build_test.go` `TestAnOrderEventWithoutItsRecipientIsSkippedWithOneWarning`

#### Scenario: Order work: A seller disabling ORDER notifications receives no ship reminder
- **WHEN** an `OrderShipReminder` event is consumed for a seller whose preferences set the ORDER type off
- **THEN** no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrder_DisabledPreferenceSkips`

#### Scenario: Order work: Payment and analytics skip the ship reminder
- **WHEN** an `OrderShipReminder` event is consumed by `payment` and by `analytics`
- **THEN** no ledger entry and no order fact is written, and nothing is sent to a DLQ
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settlement_test.go` `TestConsumer_IgnoresOrderShipReminder`, `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsSkipsOrderShipReminder`

#### Scenario: Order work: A late seller is reminded once
- **WHEN** the ship-by date of a cash-on-delivery order passes and two sweeps run
- **THEN** the seller's `ListNotifications` returns exactly one "Đơn hàng đã quá hạn gửi" notification for the order, and none before the date
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRemindsTheSellerOfALateOrderOnce`, `contexts/messaging/notification/internal/events/order_test.go` `TestShipReminderNotifiesTheSellerOnce`
