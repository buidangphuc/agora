## Why

The order has to follow its parcel: it is delivered, fails, comes back or is lost. The contract and the words of the notices have to exist before the services that decide this are built (plan `plans/logistics`, lane P).

## What Changes

- `UNDO_ACTOR_DELIVERY` and `RETURN_STATUS_CLOSED`.
- Seven notice codes for parcels, with the typed parameters `parcel_reason` and `cancel_reason`.
- Comments of `order.proto` say what the next changes do: `delivered_at`, refused tracking codes, the staff way out.
- The web views write the words of the notices and of a closed claim.
- Migration `0010_parcel`: `delivered_at`, old SHIPPED and COMPLETED orders count as delivered at their hand-over, typed tracking numbers are emptied and a tracking number is unique.
- A repair script for orders an old pod hands over after the migration.
- The dead-letter topics `logistics.events.notification.dlq` and `logistics.events.order.dlq`.

## Capabilities

### Modified Capabilities
- `undo-contract`: the new actor and claim status.
- `order-lifecycle-contract`: `auto_complete_at` counts from `delivered_at`.
- `logistics-contract`: the codes and reasons of the notices.
- `typed-app-values`: the words of the notices.
- `order-service-runtime`: the refusal reasons of a hand-over and of an early receipt; orders from before the parcels.
- `deploy-runtime`: two more dead-letter topics.

## Impact

`contracts`, `packages/web/contract`, a test of `notification`, the refusal table of `order` and the three apps, the order database, the topic lists.

## Non-goals

- No service sends the new codes, values or refusal reasons yet.

## Non-functional requirements

- `buf breaking` passes; no field, value or RPC changes its name, number or type.

## Data classification

internal: codes, tracking codes and amounts. No personal data is added.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Refusal reason | Information disclosure: a reason or its log carries user text | The three reasons are fixed names on errors without user input |
| Words of a notice | Information disclosure: a notice carries typed or personal text | The new parameters are enums and a system tracking code |
| Tracking number | Tampering: two orders carry one parcel code | A unique index |
| Repair script | Tampering: a parcel on the road is marked delivered | System codes are excluded, and a test reads the script |
| Dead-letter records | Information disclosure: kept longer than needed | 7 days retention |
| Claim of a buyer | Tampering: a closed claim is disputed again | `RETURN_STATUS_CLOSED` is its own value and not REJECTED |

## Rollout and rollback

The contract is additive and an app released before the senders never sees the new codes. `0010_parcel` runs before the new pods; after the old pods are gone, `contexts/ordering/order/scripts/repair_release_window.sql` runs once. Rollback is the previous version; the down step cannot bring the emptied tracking numbers of `orders` back, typed codes stay in `shipments`.
