## Decisions

- An empty category stays allowed: only an id that does not exist is refused. The column keeps `''` and a generated
  column `category_ref` carries the foreign key.
- `listing_variants` gets `seller_id`, set from its listing, for the unique index `(seller_id, sku)`. An update clears
  the SKUs of the listing before it writes them, so two variants can swap.
- SKU is compared as typed; case is not folded.
- A new reason has audience `none` in `contracts/testdata/refusal-reasons.json` until an app has words for it. Readers
  to set with the words: seller for `LISTING_LOCKED`, `LISTING_CHANGED`, `VARIANT_RESERVED`, `STOCK_BELOW_ZERO`,
  `SKU_INVALID`, `SKU_TAKEN`, `TITLE_LENGTH`, `DESCRIPTION_TOO_LONG`, `CURRENCY_NOT_SUPPORTED`, `CATEGORY_UNKNOWN`,
  `PRICE_OUT_OF_RANGE`, `VARIANT_PRICE_OUT_OF_RANGE`, `VARIANT_TEXT_INVALID`, `VARIANT_IMAGE_INVALID`, `BUNDLE_*`,
  `FEATURED_TOO_MANY`, `IMAGE_SIZE_OUT_OF_RANGE`; admin for `MODERATION_NOT_ALLOWED` and `LISTING_CHANGED`.
- `shops_copy.province` keeps its word form; the type difference between contexts is not changed here.

## Deltas to add with the code of tasks 2.x

Each comes with its scenarios (one of them negative), its tests and its FEATURES entries.

- `listing-attributes` (new): a listing takes no brand or a code of the brand table, a brand text of at most 50
  characters that is shown and is no filter, an origin as ISO 3166 alpha-2 and a weight of 1 to 1,000,000 grams.
- `search-query-correctness`: brand and origin are indexed, search filters and counts by brand; a saved search keeps
  its filters, holds at most 200 characters of words and exists once per user, words and filters.
- `variant-options`: every category has a size list and food has a colour list.
