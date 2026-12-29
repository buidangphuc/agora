## Why

A listing has had a shop since step S2a, but nothing outside `listing` can see it: the message `Listing` carries no shop, so a cart line, an order and a search document name only the seller. Staff rights and several shops per owner both need the shop on these rows. Step S4 of `plans/core-entities/shop.md`.

## What Changes

- `Listing.shop_id`, server-owned: `listing` fills it in every response and every `ListingChanged`, and ignores it on writes.
- `order` stores `shop_id` on cart lines and orders, taken from the listing it already reads, and returns it on `CartItem` and `Order`.
- `search` indexes `shop_id` and filters by it.
- A repeatable command of `listing` sends `ListingChanged` for every listing, so present search documents get their shop.

## Capabilities

### New Capabilities
- `order-shop-link`: the shop of a cart line and of an order
- `search-shop-filter`: the shop in the search document and the filter

### Modified Capabilities
- `listing-shop-link` (new in the open change `shop-on-listings`; this change only adds)

## Impact

Contract: additive fields on `Listing`, `CartItem`, `Order`, and the search document and filter. `order`: migration `0004`. `search`: a new field in the index. Release: one call with `catalog edge ordering growth messaging ai buyer seller admin`, then the command of `listing` in dev and staging. Run the command again after any rollback of `listing` or `search`, once the new version is back: an event handled by the version before drops `shop_id` from the search document. Archive `shop-on-listings` and `shop-rules` before this change.

## Non-goals

- Splitting orders, vouchers, money, follows, reviews or chat by shop: they stay on `seller_id`.
- A backfill of orders and cart lines: orders placed before this change keep an empty `shop_id`.
- The shop on order events.
- A call of `order` to `shop`.

## Non-functional requirements

- Checkout makes no new call and passes while `shop` is down.
- The migration adds columns with an empty default, so the version before runs on the new schema.
- The command can be repeated and stopped at any time.

## Data classification

`shop_id` is a random id of a shop: internal, public on a listing. On an order it is tied to the buyer like `seller_id` and follows the same access checks and retention.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Shop of a listing | Spoofing: a seller sends the shop of somebody else on create or update | The field is ignored on writes; `listing` reads its column |
| Shop of an order | Tampering: a stale cart line names the wrong shop | The value of the listing read at checkout wins over the cart line |
| Orders | Information disclosure: the shop opens an order to other callers | Grouping and access checks stay on `seller_id`; the access tests do not change |
| Search | Information disclosure: the filter shows hidden listings | The filter only narrows the published documents |
