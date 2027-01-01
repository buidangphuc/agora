## MODIFIED Requirements

### Requirement: A shipped order notifies the buyer with its parcel code

When a seller hands an order over, `order` SHALL write an `OrderShipped`
event (order id, buyer id, seller id, parcel code, shipped_at) to its outbox in
the same transaction as the status change, relayed to `order.events` keyed by order id.
`notification` SHALL consume it and create one `NOTIFICATION_TYPE_ORDER` notification
for the buyer, linking to `/account/orders/<order_id>`, with the code `ORDER_SHIPPED_BUYER`,
`params.order_id` and `params.tracking_code`, and no title or body. When the event has no
tracking number, or only blanks, `params.tracking_code` SHALL be unset. A redelivered event SHALL NOT create a second notification, and the notification
SHALL be skipped when the buyer has disabled `NOTIFICATION_TYPE_ORDER`. Existing consumers of
`order.events` SHALL keep working (they ignore event types they do not handle).

#### Scenario: Shipping the order notifies the buyer

- **WHEN** the seller hands the buyer's order over
- **THEN** within 30 s the buyer's `ListNotifications` contains one `NOTIFICATION_TYPE_ORDER`
  notification linking to that order and containing the tracking code
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer`

#### Scenario: Order work: A shipped order reaches the buyer feed once with its parcel code

- **WHEN** an `OrderShipped` event with a tracking code is consumed
- **THEN** the buyer has one notification with the code of a shipped order, the order id and the tracking code, and no title or body
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer`; `e2e/tests/e2e/features/notification/order_work.feature` `Order work: A shipped order reaches the buyer feed once with its parcel code`

#### Scenario: Order work: A shipped order with a blank tracking code carries only the order id

- **WHEN** an `OrderShipped` event whose tracking code is empty or only blanks is consumed
- **THEN** the notification has the code of a shipped order and the order id, and `params.tracking_code` is unset
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAShippedOrderWithABlankTrackingCodeCarriesOnlyTheOrderID`

#### Scenario: The shipment event is written with the shipment
- **WHEN** writing the `OrderShipped` outbox row of a hand-over fails
- **THEN** neither the status change nor the row is stored
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestTheHandOverCommitsWithItsEvent`

#### Scenario: Order analytics ignores the new event

- **WHEN** an `OrderShipped` event is published to `order.events`
- **THEN** `analytics`' order-facts consumer skips it and its offset advances
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsSkipsOrderShipped`
