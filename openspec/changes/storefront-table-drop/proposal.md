## Why

Since the change `storefront-removal` nothing reads or writes the table `storefronts`. It stayed one release so that a rollback could run. That release is healthy in `dev`, so step S3b of `plans/core-entities/shop.md` drops the table.

## What Changes

- Migration `0004` of `listing` drops the table `storefronts`. The down migration makes it again, empty.
- `SetFeaturedListings` no longer writes `shops_copy.featured_set`, which nothing reads since the import command is gone. The column stays for one release: the release before still writes it, so it goes with the next migration of `listing` (change `moderation-rights`).
- `buf breaking` is closed again for the RPCs of `listing.proto` and the RPCs and messages of `shop.proto` that `storefront-removal` opened.

## Capabilities

### New Capabilities

### Modified Capabilities
- `listing-shop-link`: the old table is gone, and the release before runs on the new schema

## Impact

`listing`, its migrations, `contracts/buf.yaml`. No API change. Release: `catalog` alone. Archive `storefront-removal` before this change.

## Non-goals

- Dropping `shops_copy.featured_set`: the release after this one.
- `shop_id` on orders and in the search document: step S4.

## Non-functional requirements

- The migration takes a short lock on a table without readers. The number of listings and bundles does not change.
- Two parallel changes of the featured products of one shop still wait for each other.

## Data classification

No new data. The table held public shop texts and is empty in `dev` (0 rows on 2026-12-29).

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Products | Tampering: the migration removes more than the unused table | A store test compares the rows of the other tables before and after |
| Service | Denial of service: a rollback runs on a schema it does not know | A store test runs the statements of the release before on the new schema |
| Contracts | Tampering: a later change deletes an RPC unnoticed | The exceptions are closed, a contract test pins it |
