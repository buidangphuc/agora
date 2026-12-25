## MODIFIED Requirements

### Requirement: The ALS training dataset is built point-in-time from governed inputs

`python -m featurestore dataset` SHALL build `als_interactions@v4` as of `AS_OF` (default now). It SHALL use only rows with
`ingested_at` at or before `AS_OF` that occurred in the `DATASET_WINDOW_DAYS` before it, keyed by the stitched `user_key`,
and only consented activity (capability `recommendations`) and visible reviews (capability `hidden-review-exclusion`). The buyers in the scenarios agreed to personalisation unless a scenario says otherwise.
Each (user_key, listing_id) row SHALL have:
- a `weight`, which is the sum of:
  - the tracking event weights (impression 0.5, view 1, click 2, view_cart 2.5, add_to_cart 5, add_shipping_info 6,
    add_payment_info 7, begin_checkout 8, purchase 10, any other type 0);
  - +3 if the pair is a current favourite as of `AS_OF`;
  - +2 for a review rated 4 or 5;
  - −2 for a review rated 1 or 2;
- the number of contributing interactions;
- the last occurrence time.

Rows with a weight of 0 or less SHALL be dropped.

#### Scenario: A buyer's views and favourite become one weighted row

- **WHEN** a new buyer views a listing twice and favourites it, the export cycle completes, and the dataset is built
- **THEN** the dataset has one row for that buyer and listing, with weight 5 and 3 interactions
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` `test_views_plus_favourite_is_weight_5_interactions_3`

#### Scenario: Pre-login views count toward the buyer

- **WHEN** a visitor views a listing anonymously, logs in as a new buyer and views it again with the same anonymous id,
  the export cycle completes, and the dataset is built
- **THEN** the dataset has one row for that buyer and listing, with weight 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestStitchingViews`, `contexts/ai/featurestore/tests/test_dataset.py` `test_stitched_user_key_merges_pre_login`

#### Scenario: Events after AS_OF are not in the dataset

- **WHEN** the dataset is built with `AS_OF` just before a new buyer's first event
- **THEN** the dataset has no row for that buyer
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` `test_window_and_as_of_exclusion`

### Requirement: Each dataset build writes a manifest

Each build SHALL write the dataset under `<offline dir>/datasets/als_interactions/v4/as_of=<as_of>.parquet` and a
`manifest.json` beside it. The manifest SHALL record:
- `as_of` and the window in days;
- the row, user and item counts;
- the SHA-256 of the definition;
- the input watermark;
- the SHA-256 of the dataset file.

#### Scenario: A dataset manifest describes its file

- **WHEN** the dataset is built
- **THEN** its manifest names the `as_of`, a positive row count, and a file SHA-256 equal to the SHA-256 of the dataset
  file
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` `test_manifest_sha_matches_file`
