## MODIFIED Requirements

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
