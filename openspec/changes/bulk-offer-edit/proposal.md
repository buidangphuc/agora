## Why

A seller who changes the price or the stock of 20 products opens 20 forms. `UpdateListing` replaces the whole listing, so sending it 20
times could also overwrite edits made in another tab.

## What Changes

- New call `BatchUpdateOffers`: 1 to 50 changes of price or stock, with one result per change.
- `listing` applies the changes of one listing together, and the listings independently.
- The call has an idempotency key. A repeat of the same save returns the first results and adds no stock again.
- The product table of the seller app gets the button "Sửa nhanh": price and stock become inputs, one bar saves or discards.

## Capabilities

### Modified Capabilities
- `listing-write`
- `ui-seller`

## Impact

`contracts`, `listing` (migration 0004), `gateway`, `apps/seller`, `e2e`. No new setting.

## Non-goals

- No CSV and no edit of more than one page.
- The changes of 50 listings send 50 `ListingChanged` events, the same as single edits.

## Non-functional requirements

- A save of 50 rows is at most 50 short transactions; each locks one listing only for its own write.
- The stored results take at most one row per listing and save, and are deleted after a day.

## Data classification

Internal: the stored results hold a seller id, an idempotency key, listing ids, prices and stock for one day. They are deleted with the listing.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Listings of another seller | Tampering, information disclosure | the owner comes from the principal; a foreign listing answers NOT_FOUND like an unknown one |
| Stock | Tampering by a repeated request | the result is stored in the transaction of the change, per seller, key and listing |
| Service | Denial of service | at most 50 changes per call, key of at most 64 characters, results are deleted after a day |
