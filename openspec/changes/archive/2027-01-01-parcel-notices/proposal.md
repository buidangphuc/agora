## Why

Buyer and seller are not told when a parcel moves, and a delivery that fails ends an order without a word to anybody.

## What Changes

- `notification` consumes `ParcelMoved` from `logistics.events` and stores coded notices (codes 22 to 26).
- A cancel because of the delivery tells both people (codes 27 and 28).
- `OrderShipped` becomes code 4 with the order and the parcel code; the carrier is no longer named.
- New settings `LOGISTICS_EVENTS_TOPIC`, `LOGISTICS_EVENTS_DLQ_TOPIC` and `NOTIFICATION_PARCEL_CONSUMER_GROUP`.

## Capabilities

### Modified Capabilities
- `notification-order-work`: notices of the parcel and of a cancel by delivery.
- `buyer-notifications`: the notice of a shipped order.
- `notification-service-runtime`: the parcel consumer.
- `typed-app-values`: which notices are codes.

## Impact

`contexts/messaging/notification`. The contract and the topics come from the package of the contract. No migration.

## Non-goals

- Notices of parcels to the shop.
- Codes for the other order notices.

## Non-functional requirements

- One event gives its notices at most once: the duplicate mark and all rows are one transaction.
- The parcel consumer keeps the retry budget of 25 s of the other consumers of this service.

## Data classification

Order id, parcel code and reason codes. No contact data. Logs carry no order id and no user id.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Inbox of a person | Information disclosure: a notice reaches somebody else | The reader is the buyer or seller id of the event, chosen by a fixed table |
| Amount owed to a buyer | Tampering: cash that was never paid is promised | `amount` only when `sale_paid_at` is set |
| Logs | Information disclosure: ids in logs | No order id and no user id is logged |
| Consumer | Denial of service: a broken record blocks the topic | A broken or incomplete record is dead-lettered |

## Rollout and rollback

Additive, no migration. The topics exist before the service starts. Rollback is the previous version.
