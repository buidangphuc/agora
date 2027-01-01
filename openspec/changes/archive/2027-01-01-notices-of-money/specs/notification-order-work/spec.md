## ADDED Requirements

### Requirement: The notices of an order are codes

`notification` SHALL store the reminder to pay as code 2 for the buyer with the order, the money and `payment_due_at`, linking to `/checkout/pay/<order_id>`, and a completed order as code 7 for the buyer with the order and `return_window_ends_at`, linking to `/account/orders/<order_id>`, whoever completed it. Both SHALL have the type ORDER and SHALL be skipped when the buyer switched it off. An event without its reader SHALL be acknowledged with a warning that names no user. No code of the service SHALL hold a sentence for a person.

#### Scenario: Order work: A reminder carries a code, an amount and a time

- **WHEN** an `OrderPaymentReminder` of 250000 for a buyer is delivered twice
- **THEN** the buyer has one notice with code 2, the order, 250000, the time to pay by and the link to the pay page, without a sentence, and the seller has none
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestPaymentReminderNotifiesBuyer`

#### Scenario: Order work: A completed order prompts a review once

- **WHEN** an `OrderCompleted` by the buyer and one by the system arrive, storing the notice of the second fails once, and both are delivered again
- **THEN** each buyer has one notice with code 7 and the end of the return window, and no seller has one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderCompletedNotifiesBuyer`, `contexts/messaging/notification/internal/events/order_test.go` `TestOrderCompletedTransientFailureRetries`

#### Scenario: Order work: An event without a reader is skipped

- **WHEN** a reminder and a completed order without a buyer id are consumed
- **THEN** no notice is stored, nothing goes to the dead-letter topic, and one warning each has no user id
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_build_test.go` `TestAnOrderEventWithoutItsRecipientIsSkippedWithOneWarning`

#### Scenario: Order work: The service writes no sentence

- **WHEN** the source test looks for a Vietnamese letter in the event handlers
- **THEN** there is none, and a new one fails the test with its file and line
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/no_sentence_test.go` `TestTheHandlersWriteNoSentence`

## MODIFIED Requirements

### Requirement: A seller is notified once of a new order

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification with the code `ORDER_PLACED_SELLER` for the seller of an order, linking to `/seller/orders/{order_id}`, when it consumes an `OrderPlaced` event whose `payment_method` is `PAYMENT_METHOD_COD`, or an `OrderPaidEvent` event. An `OrderPlaced` event of any other payment method SHALL create no notification. The recipient SHALL be the event's `seller_id`; an event with an empty `seller_id` SHALL be skipped without a DLQ entry. Its parameters SHALL be the order id, the value of the order (`total_amount + xu_amount`), the currency and `ship_by` as the deadline; it SHALL hold no sentence.

#### Scenario: Order work: A COD order notifies its seller at placement
- **WHEN** an `OrderPlaced` event with payment_method COD, seller "S1", total_amount 250000 and a ship_by is consumed
- **THEN** seller "S1" has exactly one notification with code 1, link_url `/seller/orders/{order_id}` and the amount 250000
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order work: An online order notifies its seller at payment
- **WHEN** an `OrderPaidEvent` with seller_id "S1" and a ship_by is consumed
- **THEN** seller "S1" has exactly one notification with code 1 and link_url `/seller/orders/{order_id}`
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
- **THEN** the seller's `ListNotifications` returns one notification with code 1 whose link_url is `/seller/orders/{order_id}`, and the buyer's list has none for that order
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderPlacedCODNotifiesSeller`

#### Scenario: Order work: A paid online order reaches the seller feed once end to end
- **WHEN** a buyer places an online-pay order and pays it through `ProcessMockPayment`
- **THEN** the seller's `ListNotifications` returns exactly one notification with code 1 for that order, and only after the payment, not at placement
- **VERIFIED BY**: e2e `features/notification/order_work.feature` "Order work: A paid online order reaches the seller feed once end to end"

#### Scenario: Order work: A new order names its value with xu
- **WHEN** a COD `OrderPlaced` with 60000 dong and 40000 xu, and an `OrderPaidEvent` with 0 dong and 100000 xu are consumed
- **THEN** each notification has the amount 100000
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestANewOrderNamesItsValueWithXu`

### Requirement: A late seller is reminded once of the shipment

`notification` SHALL create one `NOTIFICATION_TYPE_ORDER` notification for `seller_id` when it consumes an `OrderShipReminder` event, with the code `ORDER_SHIP_OVERDUE_SELLER`, the order id and `ship_by` as the deadline, linking to `/seller/orders/{order_id}`. It SHALL store no sentence. An event without a `ship_by` SHALL give a notice without a deadline. An event with an empty `seller_id` SHALL be skipped without a DLQ entry. The buyer SHALL get no notification. `payment` and `analytics` SHALL skip the event.

#### Scenario: Order work: A late shipment notifies the seller only
- **WHEN** an `OrderShipReminder` event for order "O1" of seller "S1" is delivered twice
- **THEN** seller "S1" has exactly one notification with code 3 and link_url `/seller/orders/O1`, and nobody else has one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestShipReminderNotifiesTheSellerOnce`

#### Scenario: Order work: A late shipment shows its ship-by time in Vietnam time
- **WHEN** an `OrderShipReminder` with `ship_by` 2026-11-02T17:00:00Z is consumed, and another one without `ship_by`
- **THEN** the first has this time as its deadline, which the app writes as 00:00 on 03/11/2026, and the second has no deadline
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAShipReminderCarriesItsShipByTime`, `packages/web/contract/src/views/notifications.test.ts` `writes a deadline in Vietnam time`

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
- **THEN** the seller's `ListNotifications` returns exactly one notification with code 3 for the order, and none before the date
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRemindsTheSellerOfALateOrderOnce`, `contexts/messaging/notification/internal/events/order_test.go` `TestShipReminderNotifiesTheSellerOnce`

### Requirement: Both parties are told when a delivery ends the order

When `notification` consumes an `UndoDecided` of kind CANCEL whose `cancel_reason` is `PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED` or `PICKUP_FAILED`, it SHALL store `ORDER_ENDED_BY_DELIVERY_BUYER` for the buyer and `ORDER_ENDED_BY_DELIVERY_SELLER` for the seller, both with the type `NOTIFICATION_TYPE_MONEY`, `params.order_id` and `params.cancel_reason`. They SHALL be stored whatever the preferences of the reader say (`money-notices`). The notice of the buyer SHALL carry `params.amount` and `params.currency` only when `sale_paid_at` is set and the money is above 0, and `params.xu` only when the xu is above 0. The notice of the seller SHALL carry no amount. A reader without an id SHALL be skipped with a warning without a user id, and the other one SHALL still be told.

#### Scenario: Order work: A paid order ended by delivery tells both people
- **WHEN** a cancel by delivery of an order paid online is consumed
- **THEN** the buyer notice names the amount and the seller notice does not, and both have the type MONEY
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

## REMOVED Requirements

### Requirement: A buyer is notified of the payment reminder and the expiry cancel

**Reason**: It fixes titles and bodies, and tells only two of the reasons of a cancel.

**Migration**: The reminder is in "The notices of an order are codes", the cancel in `money-notices` "A cancel tells what happens to money and goods".

### Requirement: A buyer is notified of completion and refund; a seller of a return request

**Reason**: It fixes titles and bodies and forbids the notices of approvals, rejections and owed cash.

**Migration**: The completed order is in "The notices of an order are codes", the rest in `money-notices` "Each stage tells the people it concerns" and "Later stages are told as they are reached".

### Requirement: The parties are notified of a goodwill refund

**Reason**: It fixes titles and bodies for one kind of refund.

**Migration**: `money-notices` "Each stage tells the people it concerns" covers every kind, "Whoever acted is not told" the seller who refunds himself.

### Requirement: Dates in order notifications are in Vietnam time

**Reason**: The service writes no date any more.

**Migration**: The parameter is a time; `packages/web/contract` writes it in Vietnam time (`undo-words`).
