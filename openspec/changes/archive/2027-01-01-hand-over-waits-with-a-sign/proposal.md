## Why

The consumer of `OrderShipped` in `logistics` tries an outage without end, and nothing tells anybody that an event waits. The change `logistics-never-loses-a-hand-over` left that alert as a follow-up that is due before `order` fills the parcel fields.

## What Changes

- Each attempt of the consumer has 30 s, so that a blocked store comes back as an error that is tried again.
- The gauge `logistics.parcel_event_age` is the age of the event that fails now, 0 when none does.
- The alert `ParcelHandOverWaiting` and its section of the runbook.

## Capabilities

### Modified Capabilities
- `logistics-parcels`

## Impact

`contexts/logistics/logistics`, the alert rules and `docs/runbooks`. No contract, schema or setting changes.

## Non-goals

- An alert on the lag of the consumer, or on a service that does not run.

## Non-functional requirements

- Observability: an event that fails for 15 minutes raises an alert after 5 more minutes.
- Availability: an attempt that blocks is given up after 30 s and tried again; no event is parked for it.

## Data classification

Internal: one number without labels of orders or people.

## Threat model

- A store that blocks and never answers hides the wait: the deadline of an attempt turns it into a measured error.
- A forged event that raises a false alarm: a record that can never be stored is parked at once and leaves the age at 0; only `order` writes `order.events` (ADR-0010).
- Personal data in the metric or the runbook: the gauge has no labels of orders, and the runbook reads the log line without the record.
