## Why

The shop has been the only source of name, slug, look and featured products since the changes `shop-on-listings` and `shop-rules`, but the old storefront RPCs, their table and the command that opened shops for present sellers are still there. Two ways to write a shop page can disagree. Step S3a of `plans/core-entities/shop.md`.

## What Changes

- **BREAKING** `ListingService` loses `UpsertStorefront`, `GetStorefront`, `BatchGetStorefronts` and their messages; `ShopService` loses `ImportShop`; the service scope `shop.import` goes.
- `listing` loses the storefront code, the subcommand `open-shops`, the filling of empty `shop_id` values, and every read and write of the table `storefronts`, also in the erasure.
- Migration `0003` of `listing`: `shop_id` of `listings` and `bundles` becomes `NOT NULL`. The table `storefronts` stays until step S3b, so that a rollback of this release still runs.
- `buf breaking` is opened for `listing.proto` and `shop.proto` for deleted RPCs and messages; the next change of these files closes it.

## Capabilities

### New Capabilities

### Modified Capabilities
- `listing-shop-link`: a product always has a shop; the command goes
- `shop-core`: `ImportShop` goes
- `edge-route-policy`, `domain-seller-erasure`, `storefront-customisation`, `shop-display-name`, `listing-plan-cap`, `seller-centre-contract` and each other present requirement that names the removed RPCs, as far as its text changes

## Impact

`contracts`, `listing`, `shop`, `identity` (comment and tests of the scope), `gateway`, generated clients. The screens already read `shop` and `ListFeaturedListings`.
Release: `catalog edge shop` with every context whose contract check needs it, in one call. In `dev` no listing and no bundle lacks a shop (523 and 4 rows, counted on 2026-12-29). `staging` still holds listings without a shop from an older release: its data is reset before it gets this release.
Archive `shop-service`, `erased-seller-create-guard`, `first-shop-name`, `shop-on-listings` and `shop-rules`, in this order, before this change.

## Non-goals

- Dropping the table `storefronts` and the column `shops_copy.featured_set`: step S3b.
- `shop_id` on orders and in the search document: step S4.
- Names of pages, components and tracking ids that contain the word storefront and do not use the RPCs.

## Non-functional requirements

- The migration only checks the present rows; it stops with an error when one lacks a shop and changes nothing.
- No new call and no new query.

## Data classification

No new data. The table `storefronts` holds public shop texts of sellers and is no longer written. It is empty in `dev`. A row that an older release left would no longer be erased, so the release is only for an environment where the table is empty or whose data is reset.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Shop page | Tampering: a second write path changes the name or the featured products past the rules of `shop` | The path is removed at the contract, the gateway and the service |
| Creation of shops | Elevation: a service token opens a shop for any owner | `ImportShop` and its scope are gone |
| Products | A product without a shop stays on sale outside the shop rules | `NOT NULL` in the database |
