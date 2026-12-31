## Why

- Vietnamese buyers often type without accents. The search 'dien thoai' does not find a listing titled 'Điện thoại', and the search bar suggests nothing for it.
- A saved search runs a second, lexical-only search path. The same query and filters can return other listings than the search page, which uses the retrieval engine.
- A product page has no structured data, so a search engine cannot read its price, stock and rating.

## What Changes

- The title and the description get a second, folded form in the index (standard tokenizer, lowercase, ASCII folding). Free-text search and suggestions read the exact and the folded form; an exact match scores in both and ranks first.
- `RunSavedSearch` runs the same search as `SearchListings` and reports the mode that ran.
- The product page holds one `application/ld+json` block of type `Product`.
- The search README describes how to recreate the index and keep stock, sales, rating and version fields.

## Capabilities

### Modified Capabilities
- `search-query-correctness`, `search-attribution`, `seo-metadata`

## Impact

`contexts/catalog/search` and the product page of `apps/buyer`. No contract, SQL migration, event or configuration change. The index mapping changes: an existing index must be recreated once to gain the folded fields. Until then search works as before, without accent matching.

## Design notes

- The folded fields are multi-fields of `title` and `description`. OpenSearch 2.19.5 accepts a `search_as_you_type` multi-field inside a `search_as_you_type` field (checked on the image of the stack), so no `copy_to` field is needed. The index derives them from `_source` on every write, so no write path changes.
- The folded fields are not in `additiveMapping`: an analyzer cannot be added to an open index, and the put-mapping would stop the boot.
- The exact and the folded clause add up instead of competing. A query that has only some of its accents still gains from the folded words.
- The price in the structured data is the price the page shows, a flash-sale price included, because search engines compare the two.

## Non-goals

- No Vietnamese analysis plugin, learning to rank, rewriting of empty results or top-rated sort.
- Names of variants and tags are not searched, as before.
- No web page calls `RunSavedSearch` yet, and this change adds none.

## Non-functional requirements

- One request to OpenSearch per lexical search, as before. The index grows by the folded terms of two text fields.
- A saved search in hybrid mode costs one embedding request, as the first page of the search page does.
- The product page makes no extra gateway call for the structured data.

## Data classification

No new data is collected, stored, logged or sent. The structured data repeats what the public page shows.

## Threat model

- The title and description come from a seller. `<` is escaped in the structured data, so a title that holds `</script>` cannot close the block.
- A saved search keeps its owner check, its filter validation and the visibility rules; only the search behind them changes.
- Suggestions still come from published listings only.
