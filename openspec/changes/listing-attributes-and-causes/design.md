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
  `FEATURED_TOO_MANY`, `IMAGE_SIZE_OUT_OF_RANGE`, `BRAND_UNKNOWN`,
  `BRAND_OTHER_TOO_LONG`, `ORIGIN_COUNTRY_INVALID`, `WEIGHT_OUT_OF_RANGE`; buyer for `SAVED_SEARCH_TOO_LONG`; admin for `MODERATION_NOT_ALLOWED` and `LISTING_CHANGED`.
- `shops_copy.province` keeps its word form; the type difference between contexts is not changed here.
