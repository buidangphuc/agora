## Why

The shipping fee looks only at the province of the buyer: 20,000 for Hà Nội and Hồ Chí Minh, 35,000 for every other province. A shop in Đà Nẵng that sends to a buyer in Đà Nẵng costs 35,000 and is promised in 4 days, and a parcel from Hà Nội to Hồ Chí Minh costs 20,000. A shop has a sending province since step S1, and `listing` has a copy of it since S2a, but nothing uses it. The order also forgets where it was sent from and the day the buyer was promised. Step S5 of `plans/core-entities/shop.md`.

## What Changes

- The fee and the days depend on the sending province and the province of the buyer: 20,000 and 2 days in the same province, 30,000 and 3 days in the same region, 35,000 and 4 days otherwise. Free from 500,000 per shop, as before.
- `contracts/admin-units` names the region of each province: north (15), central (11), south (8).
- `Listing.ship_from_province`, server-owned: `listing` fills it in its responses from its copy of the shop.
- `CalculateShippingFeeRequest.ship_from_province`. `PreviewCheckout` and `CreateOrder` read the province of each shop from the listings they already fetch.
- `order` stores the sending province and the promised delivery time and returns `ship_from_province`, `ship_from_name` and `estimated_delivery_at` on `Order`.
- The product page names the sending province. The order pages of the buyer, the seller and the admin show it with the promised day.

## Capabilities

### New Capabilities
- `shipping-origin`: the regions, the sending province of a listing, the fee per shop at checkout, and what the order keeps

### Modified Capabilities
- `order-address-eta`: the fee and the days follow both provinces
- `advertised-price-ui`: the shipping row of the product page names the sending province

## Impact

Contract: additive fields on `Listing`, `Order` and `CalculateShippingFeeRequest`. `order`: migration `0005`. Any change below `contracts/` releases every context. A buyer in Hồ Chí Minh pays 35,000 instead of 20,000 for a shop in Hà Nội. Archive `address-administrative-units` and `shop-on-orders-search` before this change.

## Non-goals

- Carriers, weight, size, a table of rates that staff can edit, or a fee that a shop sets.
- A backfill: an order placed before this change has no sending province and no promised day, and the pages leave the two lines out.
- The sending ward or address of a shop.
- `ship_from_province` on `ListingChanged` or in the search document: the event would keep an old province after a shop moves.
- A new call: checkout does not ask `shop`.

## Non-functional requirements

- Checkout makes no new call and passes while `shop` is down.
- The migration adds columns with an empty default, so the version before runs on the new schema.
- The read of a listing gets its province in the same query.

## Data classification

The province of a shop is public: the shop page shows it. On an order it says nothing about the buyer. The promised day is internal and is shown to the buyer, the seller and the staff who may already read the order. No new personal data, no new log field.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Fee | Tampering: a seller sends a sending province on create or update to look cheaper | The field is ignored on writes; `listing` reads its copy of the shop |
| Fee | Tampering: a buyer sends a cheap sending province to `CalculateShippingFee` | That call only shows a figure; checkout reads the province from `listing` |
| Total | Tampering: the shop moves between the preview and the order | `expected_total_amount` refuses another total than the one shown, as before |
| Order | Repudiation: nobody can tell which day was promised | The order stores the day and the province at the moment it is placed |
