## Why

A shop is a row of the seller's user id in `listing`: no id, no status, no sending place, and it lives and dies with the account. Nobody can close it and keep buying, and staff cannot stop it without banning the person. Step S1 of `plans/core-entities/shop.md` and ADR-0026: the shop becomes a service of its own. Nothing reads it yet; step S2 moves the readers.

## What Changes

- New context and service `shop` on port 50068 with `shop_db`, `platform.shop.v1.ShopService` and the topic `shop.events`.
- Scopes `shop.read` and `shop.write`, the service scope `shop.import`, the staff permissions `shop.view` and `shop.suspend`, the audit action `shop.set_suspension` with the target type `shop`.
- Public bucket `shop-images` for banners, with keys that start with the shop id.
- Gateway route, first gate for the two staff procedures, chart and settings for dev and staging.

## Capabilities

### New Capabilities
- `shop-core`

### Modified Capabilities
- `login-enforcement`
- `edge-route-policy`
- `staff-access` (new in the open change `staff-groups-voucher-team`)

## Impact

A service, a database, a topic, dead-letter topics and a bucket. Two more pods. Release order: `platform`, then `audit identity shop edge admin` in one call: the e2e scenarios of `shop` run through the gateway, so a promotion of `shop` alone to `staging` meets the old edge, is red and is removed. The storefront in `listing` stays as it is until step S3.

## Non-goals

- `shop_id` on listings, orders and the search document, the screens, the command that opens a shop for the present sellers: steps S2 and S4.
- A command that sends every shop again: with its first reader in step S2.
- Staff of a shop and several shops per owner. The data allows both.

## Non-functional requirements

- `shop` calls only `audit`, and only for a suspension. No call to it is part of checkout.
- `BatchGetShops` answers 100 ids with one query.
- An erasure is stored first and then repeated until the images are gone, also when storage or the database was down.

## Data classification

Owner id, name of the shop, province and ward are personal data, because many sellers send from home. The ward and the suspension reason go only to the owner and to staff with `shop.view`. Events hold no name, ward or reason. Logs hold fingerprints. After an erasure only a SHA-256 hash of the owner id stays for 14 days, and the shop id until its images are deleted twice.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Shop of another seller | Tampering | Every write of an owner passes `canManage`, which compares the owner |
| Suspension | Elevation: the owner reopens the shop | Two separate facts; only `shop.suspend` changes the suspension |
| Ward | Information disclosure | One function builds the answer and takes the caller; a test reads every RPC as a visitor |
| Banner | Tampering: a key of another shop | Only keys with the prefix of the shop are accepted |
| Erased owner | Tampering: a late call opens the shop again | Lock per owner and a marker that create, import and upload check |
| Suspension | Repudiation | Audit first, fails closed |
| `ImportShop` | Elevation | Service scope that no role holds, not routed at the edge |
