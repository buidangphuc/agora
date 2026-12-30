## Why

A shop has a status since step S1 and every listing names its shop since S2a, but the status has no effect: the products of a closed or suspended shop stay on sale, staff have no screen to suspend a shop, and a seller without a shop can still sell. Step S2b of `plans/core-entities/shop.md`, section 4.4.

## What Changes

- **BREAKING** `listing` refuses a new listing or bundle of a seller without a shop (`SHOP_REQUIRED`).
- One function in `listing` decides whether a seller may sell: the account is not held and the shop is active. Every way to `published` asks it under the lock of the seller.
- Closing or suspending a shop holds its published listings with the new reason `SHOP_NOT_ACTIVE`; they come back when neither the shop nor the account stops them.
- A listing held only for its shop can still be edited and deleted by its owner. Staff who moderate may reject or ban any held listing.
- `promotion` reads `shop.events`: the ads of a shop that is not active take no slot.
- Seller app: close and reopen the shop, see a suspension with its reason, open a shop before the first product. Buyer app: the page of a shop that is not active says so.
- Admin app: the area "Cửa hàng" with one page to search and suspend.

## Capabilities

### New Capabilities
- `shop-selling-rules`: when a listing may be on sale, and what closing, suspending and a ban do together
- `shop-status-screens`: closing, reopening and suspending on the screens of seller, buyer and staff

### Modified Capabilities
- `listing-shop-link` (new in the open change `shop-on-listings`)
- `seller-enforcement-hold`, `listing-moderation`, `listing-status-ownership`, and the spec that locks offers of held listings
- `admin-area-navigation` (new in the open change `staff-groups-voucher-team`; this change only adds)

## Impact

Contract: one value in `ModerationReason`. `listing`: no migration. `promotion`: migration `0003`, a consumer in the group `promotion.shop` with the dead letters `shop.events.promotion.dlq`, which exist. Release: one call with `catalog growth messaging buyer seller admin`. Archive `shop-on-listings` before this change.

## Non-goals

- Taking away the storefront RPCs, `ImportShop` and the nullable columns: step S3a.
- `shop_id` on orders and in search: step S4.
- A notice to the seller about a suspension; a purge of open orders of a closed shop: they are handled as before.
- Refusing the creation of an ad campaign in a closed shop. It takes no slot.

## Non-functional requirements

- Nothing new in checkout: it passes while `shop` is down. Editing, stock and new listings of a known shop use the copy.
- A shop of 1,200 listings is held in batches of 500 inside one transaction, as for a ban.
- Reopening and lifting take effect through the event, usually within seconds.

## Data classification

`promotion` stores owner id, shop id, status and version of a shop: internal, tied to a person through the owner id, deleted by `ShopErased` and by the erasure of the user. The suspension reason is shown to the owner of the shop and to `shop.view` only. No log line holds an id in clear.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Products of a banned or suspended seller | Elevation: reopening the shop, publishing a draft or an approval puts them on sale | One decision under the seller lock for every way to `published`; both reasons are read from their own source |
| Scam listing | Tampering: the owner closes the shop so that staff cannot take the listing down | Reject and ban work on held listings, and a banned one never returns |
| Suspension | Elevation: a member without the permission suspends | `shop.suspend` at the gateway and in `shop`; the screen only hides |
| Status of a shop | Tampering: an older event reopens it | The version is compared under the lock in both services |
