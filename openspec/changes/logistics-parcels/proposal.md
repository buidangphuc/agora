## Why

A parcel never moves today: the two calls that would move it have no caller, and an order completes without a delivery (`plans/logistics/plan.md`). The contract exists (`logistics-contract`); nothing serves it.

## What Changes

- New service `logistics` (context `logistics`, port 50069, database `logistics_db`): parcels, their history and the collected cash.
- The six calls of `LogisticsService`, one table of moves, the audit of every move.
- It makes a parcel from `OrderShipped`, hashes the ids of erased users and announces `ParcelMoved` on `logistics.events`.

## Capabilities

### New Capabilities
- `logistics-parcels`

## Impact

`contexts/logistics`, the compose stack, the topics, `units.yaml`. `edge/gateway` routes and gates the calls, and `infra/gitops` runs the service in dev and staging.

## Non-goals

- Changes of `order`: filling `OrderShipped` and following `ParcelMoved`. Until then no parcel is made.
- The app, the notices and the cash batches.

## Non-functional requirements

- Availability: an outage of `logistics` stops no browsing, checkout, payment or hand-over; its events wait in Kafka.
- A move is one transaction; two moves of one version cannot both happen.
- Personal data: no name, phone or street is stored.

## Data classification

Internal: account ids, order ids, shop ids, provinces and amounts. The note of a move is free text of staff, at most 200 characters; it stays in `parcel_events` and reaches no event, log, audit entry or tracking.

## Threat model

- Guessing a parcel code: a caller who is not buyer, seller or staff gets `NOT_FOUND`.
- A move without a trace: the audit write comes first and the call fails when it fails.
- A replayed or doubled event: processed event ids and one parcel to the buyer for each order.
- A forged `OrderShipped`: only `order` writes `order.events` (topic rules of ADR-0010).
