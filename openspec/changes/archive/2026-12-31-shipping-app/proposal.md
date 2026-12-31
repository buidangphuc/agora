## Why

The service `logistics` keeps parcels and their moves, and no screen calls it. Nobody can move a parcel (`plans/logistics/plan.md`).

## What Changes

- New app `apps/shipping` on port 3004, brand Chuồn Chuồn: sign-in without registration, "Tổng quan", "Kiện hàng", "Chi tiết kiện" and "Sự cố".
- Session preset `shipping` with its own cookies; the hand-off refuses it.
- One table of parcel words per enum, Vietnamese and English, in `@fe-platform/contract/views/parcels`.

## Capabilities

### New Capabilities
- `shipping-app`

## Impact

`apps/shipping`, `packages/web/session`, `packages/web/contract` (two new files), the npm workspace. No proto and no service changes.

## Non-goals

- Receiver, sender and items of a parcel: `order` has no call for them yet.
- Scanning, labels, cash batches, return parcels and prices (later waves of the plan).
- Parcels themselves: none exists before `order` fills `OrderShipped`.

## Non-functional requirements

- An outage of `logistics` or the gateway shows a message on each screen; a move without an answer can be sent again without moving twice.
- The screens work without new components of `packages/web/ui`.

## Data classification

Internal: parcel codes, order, shop and staff ids, provinces and amounts, and the note of a move, which is free text of staff. The app stores none of it.

## Threat model

- A stolen or shared cookie: own `__Host-`, `SameSite=Strict` cookies with 30 minutes of access, and no hand-off.
- A caller without permission: the gateway and `logistics` enforce `shipment.view` and `shipment.edit`; the app checks them again before a move.
- A move sent twice: one request key per parcel, sent again with the same payload.
- Leak of an order id or parcel code: no query and no code in the access log, no referrer, no index, no search in the sign-in return path.
