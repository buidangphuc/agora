# logistics

The parcels of Chuồn Chuồn: their states, moves and history (ADR-0028). `order` stays the only writer of an order and follows the parcel from `logistics.events`.

Port 50069, database `logistics_db`, contract `platform.logistics.v1`. It calls only `audit`. The gateway routes all six calls and gates the five staff calls.

## Moves

| From | To |
|---|---|
| `awaiting_pickup` | `picked_up`, `cancelled` (needs a reason) |
| `picked_up` | `in_transit`, `out_for_delivery` (same province only), `lost`, `damaged` |
| `in_transit` | `out_for_delivery`, `lost`, `damaged` |
| `out_for_delivery` | `delivered`, `delivery_failed` (needs a reason), `lost`, `damaged` |
| `delivery_failed` | `out_for_delivery` (below 3 failed attempts), `returning`, `lost`, `damaged` |
| `returning` | `returned`, `lost`, `damaged` |

The other states are final. A move needs `shipment.edit`, writes the audit action `parcel.move` (target state, reason, expected version and request key) first and fails closed, then in one transaction changes the parcel, adds one `parcel_events` row and one outbox row, and at `delivered` with an amount to collect one `cod_cash` row. A repeated `request_key` answers the present parcel and changes nothing; the same key with another move is refused as `MOVE_NOT_ALLOWED`. A note over 200 characters and a batch outside 1 to 50 moves send an ErrorInfo reason (`PARCEL_NOTE_LENGTH`, `PARCEL_MOVES_COUNT`).

## Events

The group `logistics.orders` reads `OrderShipped` and makes one parcel to the buyer for each order; the parcel code is the tracking code of the event. An event with none of the parcel fields is skipped, because it is an event of an older version; one with only some of shop, provinces and currency goes to the dead letters. Any other error, such as a database that is down, is tried again without end, one event at a time, so a parcel appears later, as long as Kafka still keeps the event: `order.events` sets no retention of its own, so the broker default applies, and an event older than that is gone. The gauge `logistics.parcel_event_age` is the age of the event that fails now, 0 when none does; each attempt has 30 s, and the alert `ParcelHandOverWaiting` fires when the age stays above 900 s (`docs/runbooks/alerts.md`). An event that cannot be read, is half filled, names a code that is taken or is refused by the database (SQLSTATE class 22, 23 or 54) goes to `order.events.logistics.dlq` at once and counts `logistics.parcel_events_refused`, which raises the alert `ParcelNotCreated` (`docs/runbooks/alerts.md`). The group `logistics.erasure` reads `UserErased` and replaces buyer, seller and actor ids with their SHA-256. `ParcelMoved` goes to `logistics.events`, keyed by order id.

## Data

| Table | Holds |
|---|---|
| `parcels` | One row per parcel, one to the buyer per order; no name, phone or street |
| `parcel_events` | One row per version; the note of staff is at most 200 characters |
| `cod_cash` | Cash collected, one row per parcel, never changed |
| `erased_users` | SHA-256 of an erased user id. The same erasure empties `parcel_events.note` of the parcels of the user |
| `processed_events` | Events already applied |
| `outbox_events` | `ParcelMoved`; a sent one is deleted after 7 days |

`erased_users` and `processed_events` rows are deleted after 14 days.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | required | `logistics_db`, login `logistics_app` |
| `KAFKA_BROKERS` | local default | Required in `staging` and `prod` |
| `UPSTREAM_AUDIT_ADDR` | required | Audit service |
| `LOGISTICS_EVENTS_TOPIC` | `logistics.events` | Topic of the outbox |
| `ORDER_EVENTS_TOPIC` | `order.events` | Source of `OrderShipped` |
| `LOGISTICS_ORDER_CONSUMER_GROUP` | `logistics.orders` | |
| `LOGISTICS_ORDER_DLQ_TOPIC` | `order.events.logistics.dlq` | |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Source of `UserErased` |
| `LOGISTICS_ERASURE_CONSUMER_GROUP` | `logistics.erasure` | |
| `LOGISTICS_ERASURE_DLQ_TOPIC` | `identity.events.logistics.dlq` | |
| `PARCEL_STUCK_AFTER` | `72h` | A parcel that is not final and was not moved for this long is stuck |

## Test

`go test ./contexts/logistics/logistics/...` needs Docker.
