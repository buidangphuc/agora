## ADDED Requirements

### Requirement: A waiting hand-over is visible

The service SHALL give up an attempt on an `OrderShipped` after 30 seconds, SHALL report the age of the event that fails now and 0 when none does, and SHALL raise an alert when that age stays above 900 seconds.

#### Scenario: Logistics parcels: A waiting shipped order is measured
- **WHEN** the store fails for an OrderShipped, then stores it, or a record is refused for good
- **THEN** `logistics.parcel_event_age` is above 0 only during the outage
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestAWaitingShippedOrderIsMeasured`

#### Scenario: Logistics parcels: A panic ends the wait
- **WHEN** the handler panics for an OrderShipped that was waiting
- **THEN** the age is 0
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestAPanicEndsTheWaitOfAShippedOrder`

#### Scenario: Logistics parcels: A blocked store is given up and measured
- **WHEN** the store does not answer
- **THEN** the attempt ends after 30 seconds with an error that is tried again, and the age is reported
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/waiting_test.go` `TestABlockedShippedOrderIsGivenUpAndMeasured`

#### Scenario: Logistics parcels: The running service reports the age
- **WHEN** the service runs
- **THEN** it reports the counter of refusals and the age
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/parcel_metrics_wiring_test.go` `TestRunReportsTheParcelEventMeasures`

#### Scenario: Logistics parcels: A waiting hand-over raises an alert
- **WHEN** the age stays above 900 seconds for 5 minutes
- **THEN** ParcelHandOverWaiting fires, and ends when the age is 0
- **VERIFIED BY**: `infra/observability/tests/test_parcel_alert.py` `test_a_waiting_hand_over_fires`
