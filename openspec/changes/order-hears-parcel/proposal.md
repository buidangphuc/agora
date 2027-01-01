## Why

`logistics` says where a parcel is, but the order does not listen: it stays SHIPPED when the parcel is delivered, comes back or is lost (plan `plans/logistics`, lane E).

## What Changes

- `order` consumes `ParcelMoved` and applies the five final states to the order.
- Refused events go to `logistics.events.order.dlq`; two metrics and two alerts report them.
- `OrderCancelled.previous_status` is SHIPPED for an order that was handed over.
- The nightly comparison reads written-off reservations and reports orders that hang on the road.
- The saga view shows a written-off reservation and a delivered cash order.

## Capabilities

### New Capabilities
- `order-parcel-events`: an order follows the events of its parcel.

### Modified Capabilities
- `stock-reconciliation`: written-off reservations and hanging orders.
- `order-read-access`: the saga view of both cases above.

## Impact

`contexts/ordering/order`, the alert rules and three runbooks.

## Non-goals

- No second cancel path, no call to `logistics`, no parcel to the shop.

## Non-functional requirements

- An outage loses no event, and one refused event does not delay the next.
- One record is handled at a time; the topic has one partition.

## Data classification

internal: order ids, tracking codes, states and times. No personal data is added.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Order state | Spoofing: an event names an order it is not about | The code must be the tracking code of the order; only `logistics` writes the topic |
| Order state | Tampering: a late or repeated event undoes a later state | The table, compare-and-set writes and `processed_events` |
| Consumer | Denial of service: one bad record blocks the topic | Permanent errors are dead-lettered; a lost race is limited to 3 rounds |
| Logs | Information disclosure: account ids in a refusal | The log carries order id, event id, state and error only |
| Change of an order | Repudiation: who cancelled it | The cancel reason names the end of the parcel |

## Rollout and rollback

The consumer starts at its group offset. Rollback is the previous version; no schema changes.
