## Why

The consumer of `OrderShipped` in `logistics` gives up after 5 minutes and parks the event. Once `order` fills the parcel fields, such an order has no parcel, nothing moves it and nobody is told. ADR-0028 says that the parcel appears later.

## What Changes

- The consumer of `OrderShipped` tries without end, one record at a time, as the erasure consumer does.
- An error of the database of class 22, 23 or 54 is permanent, so that one bad record does not stop the others.
- The cluster Prometheus keeps 26 hours, so that the alert can look 24 hours back.
- A counter of permanent refusals, the alert `ParcelNotCreated` and its section of the runbook.

## Capabilities

### Modified Capabilities
- `logistics-parcels`

## Impact

`contexts/logistics/logistics`, the alert rules and `docs/runbooks/alerts.md`. No contract, schema or setting changes.

## Non-goals

- Changes of `order`, and a check that compares the two services.
- An alert on the age of an event that waits, or on the lag of the consumer. It is a follow-up that is due before the parcel fields of `order` are released.

## Non-functional requirements

- Availability: an outage of the database delays parcels and loses none while Kafka still keeps the events (`order.events` has the retention of the broker default); hand-over, checkout and payment do not wait for `logistics`.
- Ordering: one record at a time, so a waiting event holds the later ones of `order.events` back until it is stored.

## Data classification

Internal: a counter without labels of orders or people. The dead letters keep the account ids of the event for 7 days, as before.

## Threat model

- A forged or broken event that blocks all others: what can never be stored is parked at once; only `order` writes `order.events` (ADR-0010).
- A refusal that nobody sees: the counter starts at 0 and the alert also fires for a series that appears above 0.
- Personal data in the runbook step: it prints the headers of a dead letter and not its value.
