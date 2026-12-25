## ADDED Requirements

### Requirement: A late seller is reminded once

Every lifecycle sweep tick SHALL select at most 100 orders, earliest `ship_by` first, that are `Paid`, or `Pending` with cash on delivery, whose `ship_by` is before the time of the tick, that have no `ship_reminder_sent_at`, and whose seller is not banned. For each one it SHALL stamp `ship_reminder_sent_at` and write one `OrderShipReminder` outbox row in one transaction, and only if the order still meets these conditions at the moment of the write. The pass SHALL change nothing else of the order. A late order SHALL NOT be cancelled.

#### Scenario: Late shipment: A paid and a cash-on-delivery order are reminded after their ship-by date
- **WHEN** the ship-by date of a `Paid` order and of a `Pending` cash-on-delivery order is reached, and then passes
- **THEN** neither is reminded at the date itself, each has one `OrderShipReminder` row with its seller and its `ship_by` afterwards, and both keep their status
- **VERIFIED BY**: `contexts/ordering/order/internal/order/late_shipment_test.go` `TestALateOrderIsRemindedAfterItsShipByDate`

#### Scenario: Late shipment: Later sweeps do not remind again
- **WHEN** three more ticks run after the reminder
- **THEN** the order still has one `OrderShipReminder` row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/late_shipment_test.go` `TestALateOrderIsRemindedOnce`

#### Scenario: Late shipment: Two replicas send one reminder
- **WHEN** eight replicas stamp the same late order at the same time
- **THEN** one of them wins, the others get a status conflict, and one outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestConcurrentShipRemindersHaveOneWinner`

#### Scenario: Late shipment: Orders that need no reminder get none
- **WHEN** the ship-by date has passed for a shipped, a completed, a cancelled and an unpaid online order and for an order of a banned seller, and an order has no ship-by date
- **THEN** none of them is selected, a stamp is refused for each, and no outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestOnlyUnshippedOrdersOfActiveSellersAreLate`

#### Scenario: Late shipment: An order that ships after it was selected gets no reminder
- **WHEN** an order is selected as late and is shipped before it is stamped
- **THEN** the stamp is refused and no outbox row exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestAnOrderShippedAfterTheReadGetsNoReminder`

#### Scenario: Late shipment: The stamp and the event commit together
- **WHEN** building the outbox row fails
- **THEN** the order has no stamp and is still selected
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestAFailedShipReminderEventLeavesNoStamp`

#### Scenario: Late shipment: One tick handles one batch
- **WHEN** 105 orders are late
- **THEN** the first read returns the 100 with the earliest ship-by dates, and the read after they are stamped returns the other 5
- **VERIFIED BY**: `contexts/ordering/order/internal/store/late_shipment_test.go` `TestLateShipmentsAreReadInBatches`

#### Scenario: Late shipment: A failed read stops no other pass
- **WHEN** the read of the late orders fails
- **THEN** the error is logged and every other pass of the tick does its work
- **VERIFIED BY**: `contexts/ordering/order/internal/order/lifecycle_isolation_test.go` `TestLifecyclePassThatCannotReadItsWorkStopsNoOtherPass`

#### Scenario: Late shipment: The running service writes the reminder
- **WHEN** the service runs its sweep while a paid order is late
- **THEN** exactly one `OrderShipReminder` row exists for the order after several ticks
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepRemindsTheSellerOfALateOrderOnce`
