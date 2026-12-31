## Why

The order has to follow its parcel: it is delivered, fails, comes back or is lost. The contract and the words of the notices have to exist before the services that decide this are built (plan `plans/logistics`, lane P).

## What Changes

- `UNDO_ACTOR_DELIVERY` and `RETURN_STATUS_CLOSED`.
- Seven notice codes for parcels, with the typed parameters `parcel_reason` and `cancel_reason`.
- Comments of `order.proto` say what the next changes do: `delivered_at`, refused tracking codes, the staff way out.
- The web views write the words of the notices and of a closed claim.

## Capabilities

### Modified Capabilities
- `undo-contract`: the new actor and claim status.
- `order-lifecycle-contract`: `auto_complete_at` counts from `delivered_at`.
- `logistics-contract`: the codes and reasons of the notices.
- `typed-app-values`: the words of the notices.

## Impact

`contracts`, `packages/web/contract`, a test of `notification`.

## Non-goals

- No service sends the new codes or values yet.

## Non-functional requirements

- `buf breaking` passes; no field, value or RPC changes its name, number or type.

## Data classification

internal: codes, tracking codes and amounts. No personal data is added.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Words of a notice | Information disclosure: a notice carries typed or personal text | The new parameters are enums and a system tracking code |
| Claim of a buyer | Tampering: a closed claim is disputed again | `RETURN_STATUS_CLOSED` is its own value and not REJECTED |

## Rollout and rollback

Additive. An app released before the senders never sees the new codes. Rollback is the previous version.
