## Why

The service `shop` exists and nobody reads it. Listings do not name the shop that sells them, the name of a shop comes from the storefront of `listing`, chat shows the personal name of the seller, and the sellers of today have no shop. Step S2a of `plans/core-entities/shop.md`. This step only adds and refuses nothing; the rules follow in S2b.

## What Changes

- `listing` keeps a copy of each shop from `shop.events`, writes `shop_id` on listings and bundles, and stores whether the account is held.
- The command `open-shops` of `listing` opens a shop for every seller of today from the storefront, with the sending place Hà Nội. The command `resend` of `shop` fills an empty copy.
- Featured products get their own table and two RPCs.
- Onboarding asks for name, province and ward and opens the shop. `/seller/shop` edits the shop, and opens one for a seller without a shop.
- Buyer app, seller app and `notification` read the shop from `shop`. The fallback is "Shop #...", never the personal name. `/shop/...` takes a shop id, an owner id or a slug.
- Seed and e2e helpers open a shop for each seller.

## Capabilities

### New Capabilities
- `listing-shop-link`: copy, `shop_id`, featured products, the command
- `shop-screens`: where a shop name comes from, the address of a shop page, opening and editing a shop

### Modified Capabilities
- `shop-core` (new in the open change `shop-service`; this change only adds)
- `edge-route-policy`
- `shop-display-name`, `buyer-notifications`, `notification-service-runtime`, `seo-metadata`, `ui-shop-storefront`, `ui-product-detail`, `seller-shop-customisation-ui`, `ui-seller`, `seller-getting-started`, `listing-plan-cap`, `ui-cart-checkout`, `ui-orders`, `ui-account`, `deploy-runtime`
- `seller-onboarding-ui` (the requirement comes from the open change `first-shop-name`)

## Impact

Contract: 2 RPCs in `ListingService`. `listing`: migration `0002`, a consumer, a client of `shop`. `notification` calls `shop` instead of `listing`. Release order: one call with `shop catalog edge messaging buyer seller`, then the command `open-shops`, again after any rollback. Archive `shop-service`, `first-shop-name` and `erased-seller-create-guard` before this change.

## Non-goals

- Refusing a listing without a shop, holding the products of a closed shop, the admin page: step S2b.
- Taking away the storefront RPCs and `ImportShop`: step S3a. They keep working and nothing in the apps calls them.
- `shop_id` on orders, carts, events and the search document: step S4.
- Carrying over banners; choosing a slug on the screen.

## Non-functional requirements

- A listing is created while `shop` is down. The look-up of an unknown shop waits 2 seconds at most, outside the transaction.
- The command can be repeated and stopped at any time.
- Lists of names use one call for at most 100 shops.

## Data classification

The copy holds shop id, owner id, status, province and version: internal, tied to a person through the owner id, deleted with the erasure. Name, ward and suspension reason are not copied and not logged. The ward goes to its owner only.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Name of a seller | Information disclosure: the personal name appears where the shop has none | One label function; the fallback comes from the id |
| Erased seller | An old event or the look-up brings the shop back | The copy is written under the seller lock after the erased marker is checked |
| Featured products | Tampering: products of somebody else, or hidden ones shown | Ownership is checked at the write; visitors get published ones only |
| `ImportShop` | Elevation: the running service opens shops | Only the command uses the scope `shop.import` |
| Copy | Tampering: an older event wins | Version is compared under the lock |
