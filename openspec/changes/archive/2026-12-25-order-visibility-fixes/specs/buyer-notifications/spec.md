## MODIFIED Requirements

### Requirement: Shipping an order notifies the buyer

When a seller creates a shipment for an order, `order` SHALL write an `OrderShipped`
event (order id, buyer id, seller id, carrier, tracking number, shipped_at) to its outbox in
the same transaction as the shipment, relayed to `order.events` keyed by order id.
`notification` SHALL consume it and create one `NOTIFICATION_TYPE_ORDER` notification
for the buyer, linking to `/account/orders/<order_id>` and naming the carrier and tracking
number. When the event has no tracking number, or only blanks, the body SHALL name the order and
SHALL NOT mention a tracking number. A redelivered event SHALL NOT create a second notification, and the notification
SHALL be skipped when the buyer has disabled `NOTIFICATION_TYPE_ORDER`. Existing consumers of
`order.events` SHALL keep working (they ignore event types they do not handle).

#### Scenario: Shipping the order notifies the buyer

- **WHEN** the seller creates a shipment with a tracking code for the buyer's order
- **THEN** within 30 s the buyer's `ListNotifications` contains one `NOTIFICATION_TYPE_ORDER`
  notification linking to that order and containing the tracking code
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer`

#### Scenario: A shipment without a tracking code names the order instead

- **WHEN** an `OrderShipped` event with an empty or blank tracking code is consumed
- **THEN** the body of the buyer's notification names the order, is not empty and does not contain "Mã vận đơn"
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_text_test.go` `TestAShippedOrderWithoutATrackingCodeNamesTheOrderInstead`

#### Scenario: The shipment event is written with the shipment

- **WHEN** creating the shipment fails after the outbox row would have been written
- **THEN** neither the shipment nor the `OrderShipped` outbox row is stored
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_OutboxSameTransaction_Postgres`

#### Scenario: Order analytics ignores the new event

- **WHEN** an `OrderShipped` event is published to `order.events`
- **THEN** `analytics`' order-facts consumer skips it and its offset advances
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsSkipsOrderShipped`
