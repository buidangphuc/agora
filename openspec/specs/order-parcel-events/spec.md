# order-parcel-events Specification

## Purpose
An order moves by the events of its parcel, and an event that is refused is reported without stopping the others.

## Requirements

### Requirement: An order follows the events of its parcel

`order` SHALL read `platform.logistics.v1.ParcelMoved` and apply only parcels to the buyer in a final state, by this table. An order whose tracking code is not the code of the parcel SHALL NOT change. A repeat SHALL change nothing.

| Order | `DELIVERED` | `RETURNED`, `CANCELLED`, `LOST`, `DAMAGED` |
|---|---|---|
| SHIPPED, not delivered | delivered at `occurred_at` | cancelled with `PARCEL_RETURNED`, `PICKUP_FAILED`, `PARCEL_LOST`, `PARCEL_DAMAGED` |
| SHIPPED, delivered | nothing | refused |
| COMPLETED | delivered when it was not, else nothing | refused |
| CANCELLED | refused | the same reason: nothing, else refused |
| PENDING, PAID | refused | refused |

#### Scenario: Parcel events: a final state moves the order by the table
- **WHEN** a parcel to the buyer reaches `DELIVERED`, `RETURNED`, `CANCELLED`, `LOST` or `DAMAGED`, and the event arrives twice
- **THEN** the order moves as the table says once, and a state that does not fit the order is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestParcelStatesMoveAnOrderByTheTable`; `contexts/ordering/order/internal/events/parcel_pg_test.go` `TestParcelStatesMoveARealOrder`; `contexts/ordering/order/internal/app/broker_test.go` `TestRunFollowsAParcelFromTheBroker`

#### Scenario: Parcel events: a parcel to the shop changes nothing
- **WHEN** a parcel to the shop reaches a final state
- **THEN** no order is read or changed
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestAParcelToTheShopChangesNothing`

#### Scenario: Parcel events: a state that order does not know is skipped
- **WHEN** an event carries the state 0 or one the enum does not have
- **THEN** it is acknowledged with a warning and no order is read
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestAnUnknownStateIsAcknowledgedWithAWarning`

#### Scenario: Parcel events: a parcel of another code is refused
- **WHEN** the code of the event is not the tracking code of the order
- **THEN** the event is refused and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestAParcelOfAnotherCodeIsRefused`

#### Scenario: Parcel events: an erased buyer does not stop the parcel
- **WHEN** the ids of the event are not those of the order
- **THEN** the order follows the parcel
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestAnErasedBuyerDoesNotStopTheParcel`

#### Scenario: Parcel events: a lost race is decided again
- **WHEN** another write moves the order between the read and the write
- **THEN** the order is read and decided again, at most 3 times, after which the event is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestALostRaceIsDecidedAgain`

#### Scenario: Parcel events: the cancel of a shipped order says it was shipped
- **WHEN** an order that was handed over is cancelled, paid or not
- **THEN** `OrderCancelled.previous_status` is `ORDER_STATUS_SHIPPED`
- **VERIFIED BY**: `contexts/ordering/order/internal/events/envelope_test.go` `TestCancelledEnvelopeMatchesContract`

### Requirement: A refused parcel event does not stop the others and is reported

An event that no retry can apply SHALL go to the dead-letter topic, be counted and logged without account ids. An outage SHALL be tried again without a limit. Both SHALL raise an alert.

#### Scenario: Parcel events: a refused event does not stop the next one
- **WHEN** the order of the first record refuses the change in the database
- **THEN** that record alone is on `logistics.events.order.dlq` and the next one is applied
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_loop_test.go` `TestAPoisonOrderDoesNotStopTheNextOne`

#### Scenario: Parcel events: an outage loses no event
- **WHEN** the database fails 12 times and then answers
- **THEN** the event is applied and nothing is dead-lettered
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_loop_test.go` `TestADatabaseOutageLosesNoParcelEvent`

#### Scenario: Parcel events: only an outage is tried again
- **WHEN** the write fails with a database error of class 22, 23 or 54, or with an undo that cannot be calculated
- **THEN** the event is refused; every other error is tried again
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestOnlyAnOutageIsTriedAgain`

#### Scenario: Parcel events: an unreadable event is refused
- **WHEN** the envelope or the payload is broken, a required field is missing or the order is not there
- **THEN** the event is refused and no order is changed
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_test.go` `TestAnUnreadableParcelEventIsRefused`

#### Scenario: Parcel events: refused and waiting events are measured
- **WHEN** an event is refused, and another fails in an outage and later succeeds
- **THEN** `order.parcel_events_refused` counts the refusal and `order.parcel_event_age` is above 0 only during the outage
- **VERIFIED BY**: `contexts/ordering/order/internal/events/parcel_metrics_test.go` `TestRefusedAndWaitingParcelEventsAreMeasured`

#### Scenario: Parcel events: a refusal and a long wait raise an alert
- **WHEN** a refusal is counted, or an event has waited for more than 15 minutes, for 5 minutes
- **THEN** `ParcelEventRefused` or `ParcelEventWaiting` fires, and `ParcelEventWaiting` ends when the age is 0
- **VERIFIED BY**: `infra/observability/tests/test_order_parcel_alerts.py` `test_a_refused_parcel_event_fires`, `infra/observability/tests/test_order_parcel_alerts.py` `test_a_waiting_parcel_event_fires_and_ends_at_zero`
