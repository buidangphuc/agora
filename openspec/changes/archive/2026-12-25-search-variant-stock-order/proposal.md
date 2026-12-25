## Why

A `ListingStockChanged` carries only the variants that changed, but the read-model kept one stock version per listing. Two events in the wrong order lost data:

- An event of variant V1 that arrived after a newer event of variant V2 was dropped, so a sold-out V1 still matched the variant filters.
- A `ListingChanged` older than the last stock event replaced the variants, and their stock with them, while the base stock was kept.

## What Changes

- Every nested variant of a listing document has its own `stock_version`. A stock event and a listing event write the stock of a variant only when they are newer than that version.

## Capabilities

### Modified Capabilities
- `search-stock-read-model`

## Impact

`contexts/catalog/search` only: the two write scripts and one more field in the nested `skus` of the index, which `EnsureIndex` adds to an existing index. No contract or configuration change.

## Non-goals

- A stock event of a variant that the document does not hold yet stays ignored, as a stock event of an unknown listing is.
- A listing event whose tag classification failed still keeps the stored variants as they are.

## Non-functional requirements

- Still one atomic update request per event. The scripts compare the variants of one listing in memory.

## Data classification

No personal data. The new field is an event time.

## Threat model

- The version comes from the event envelope, as the base stock version does. No new input, caller or permission.
