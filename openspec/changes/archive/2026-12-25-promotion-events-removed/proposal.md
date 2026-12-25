## Why

`promotion` writes `VoucherChanged` and `FlashSaleChanged` to an outbox and relays them to `promotion.events`. No service consumes the topic, and no
planned package needs it. The events are incomplete too: an update, a deactivation or a redemption sends none.

## What Changes

- **BREAKING** The messages `VoucherChanged` and `FlashSaleChanged` leave the contract, and the topic `promotion.events` is no longer created.
- `promotion` drops the table `promotion_outbox` (migration `0005`), the relayer, the purge job and the settings `PROMOTION_EVENTS_TOPIC` and `OUTBOX_*`.

## Capabilities

### Modified Capabilities
- `promotion-service-runtime`, `promotion-user-erasure`, `promotion-admin-audit`, `promotion-shop-voucher-audit`

## Impact

`contexts/growth/promotion`, `contracts`, the topic lists of compose and GitOps, documents. No caller of the RPCs changes.

## Non-goals

- The other topics and the outboxes of the other services stay.
- The preference `NOTIFICATION_TYPE_PROMOTION` stays; no screen shows it.

## Non-functional requirements

- One insert less per voucher and per campaign, and two background jobs less.

## Data classification

No new data. The dropped table held copies of vouchers and campaigns with the id of the principal who created them.

## Threat model

- One topic less that a workload could write to. Creating a voucher or a campaign keeps its authorization and its audit event.
