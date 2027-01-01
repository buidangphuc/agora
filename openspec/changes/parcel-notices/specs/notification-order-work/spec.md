## ADDED Requirements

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

## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: A seller is notified once of a late shipment

**Reason**: Its last scenario promised a text for a shipment without a tracking code, which no longer exists.

**Migration**: See "A late seller is reminded once of the shipment".
