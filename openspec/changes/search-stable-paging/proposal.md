## Why

- A hybrid search asked each leg for `from + size` candidates, at least 50. From the second page on, the pool grew, the fused order changed, and a buyer saw a listing twice or never. A listing at rank 55 of both legs scores 2/115, more than the first of one leg (1/61), so it appears only when the pool grows and moves every later listing by one place.
- A price sort had no second key. Listings of one price came in the internal order of the index, which changes when a listing is updated, so pages of equal prices repeated and skipped listings.

## What Changes

- Each leg of a hybrid search always reads `HYBRID_FUSION_WINDOW` candidates. The minimum of 50 is removed.
- `SORT_BY_PRICE_ASC` and `SORT_BY_PRICE_DESC` order equal prices by listing id, as the newest and best-selling sorts do.

## Capabilities

### Modified Capabilities
- `search-retrieval`, `search-query-correctness`

## Impact

`contexts/catalog/search` only. No contract, data, event, index mapping or configuration change.

## Non-goals

- A page that crosses the end of the fusion window, and the change to lexical paging behind it, stay as they are.
- Paging over listings that are created, deleted or repriced between two requests.

## Non-functional requirements

- The first page of a hybrid search reads up to 200 candidates per leg instead of 50, the cost that a page at offset 150 already had. It is one request per leg, as before, and the reranker still reads the first 20.
- `HYBRID_FUSION_WINDOW` bounds the cost and can be lowered.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The size of the pool comes from the configuration and no longer from the request, so a caller cannot raise it.
- Filters and visibility rules of both legs are unchanged.
