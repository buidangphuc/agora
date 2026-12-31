## ADDED Requirements

### Requirement: No shipped order is given up

The service SHALL try an `OrderShipped` again without end while the error is not permanent, SHALL park only a record that can never be stored, and SHALL make every such refusal visible to an operator.

#### Scenario: Logistics parcels: A long outage parks nothing
- **WHEN** an OrderShipped arrives while the database is down for longer than the retry budget of other consumers
- **THEN** the event is not parked and the parcel appears when the database is back
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/orders_outage_test.go` `TestAShippedOrderWaitsOutALongOutage`

#### Scenario: Logistics parcels: A bad record does not stop the next one
- **WHEN** the database refuses the data of one OrderShipped and another one follows
- **THEN** the first is parked and the second becomes a parcel
- **VERIFIED BY**: `contexts/logistics/logistics/internal/app/orders_outage_test.go` `TestABadShippedOrderDoesNotStopTheNextOne`

#### Scenario: Logistics parcels: A refused shipped order is counted
- **WHEN** an OrderShipped is refused for good
- **THEN** the counter of refused events grows, and a parcel, another event or an outage leave it alone
- **VERIFIED BY**: `contexts/logistics/logistics/internal/events/refused_test.go` `TestARefusedShippedOrderIsCounted`

#### Scenario: Logistics parcels: A refused shipped order raises an alert
- **WHEN** the counter of refused events grows
- **THEN** ParcelNotCreated fires and names the runbook
- **VERIFIED BY**: `infra/observability/tests/test_parcel_alert.py` `test_a_refused_shipped_order_fires`
