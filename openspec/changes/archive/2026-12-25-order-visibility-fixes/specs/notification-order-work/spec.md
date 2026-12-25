## ADDED Requirements

### Requirement: A seller is notified once of a late shipment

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

#### Scenario: Order work: A late seller is reminded once and ships without a tracking code
- **WHEN** the ship-by date of a cash-on-delivery order passes, two sweeps run, and the seller then ships the order without a tracking code
- **THEN** the seller's `ListNotifications` returns exactly one "Đơn hàng đã quá hạn gửi" notification for the order, and none before the date
- **AND** the buyer's list returns one shipped notification that does not mention a tracking code
- **VERIFIED BY**: `e2e/tests/e2e/features/notification/order_work.feature` `Order work: A late seller is reminded once and ships without a tracking code`
