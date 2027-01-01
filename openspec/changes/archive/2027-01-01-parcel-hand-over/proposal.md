## Why

A tracking code typed by a seller names no parcel: it can be empty, wrong or used twice, and `logistics` gets no parcel from such an event. `order` knows the order and makes the code (plan `plans/logistics`, lane H).

## What Changes

- Every way of shipping makes the parcel code and sends the full `OrderShipped` in one transaction.
- A typed code is refused; the carrier of a request is ignored; a shipment has no carrier and no checkpoint.
- The event id comes from the order id.
- Checkout refuses a cart whose listing names no shop or sending province.
- Golden files of `OrderShipped` that `logistics` reads.

## Capabilities

### Modified Capabilities
- `order-lifecycle-guards`: the hand-over, its code and its retry.
- `order-admin-audit`: the shipment event has no carrier.
- `order-service-runtime`: the hand-over reads the listing as the service.
- `shipping-origin`: a hand-over knows shop and province.
- `logistics-parcels`: the event of `order`.

## Impact

`contexts/ordering/order`, a contract test of `contexts/logistics/logistics`, `units.yaml`. The seller app and the e2e flows that send a code are refused until they stop.

## Non-goals

- No removal of `CreateShipment`, `GetShipmentTracking` or the shipment tables.

## Non-functional requirements

- A hand-over runs at most 5 transactions and reads `listing` at most once, before them.

## Data classification

internal: ids, codes, provinces and amounts. No personal data is added to the event or the log.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Parcel code | Tampering: a seller sends the code of another parcel | A typed code is refused; a unique index |
| Parcel code | Spoofing: a code is guessed from the last one | Random digits from the system source |
| Listing read | Elevation of privilege: the service identity reads for a user | `listing.read` only, after the access check; only shop and province are used |
| Hand-over | Denial of service: codes collide without end | At most 5 transactions |
| Log | Information disclosure: the address or listing is logged | Only order id, shipment id and code |

## Rollout and rollback

No migration and no contract change. Apps that still send a code are refused. Rollback is the previous version; events already sent stay valid.
