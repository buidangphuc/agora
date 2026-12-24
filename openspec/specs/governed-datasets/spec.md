# governed-datasets Specification

## Purpose
Defines the governed, point-in-time training dataset (als_interactions) built by featurestore, its manifest,
and the rule that recsys trains only from it and records the dataset lineage on every model.

## Requirements

### Requirement: The ALS training dataset is built point-in-time from governed inputs

`python -m featurestore dataset` SHALL build `als_interactions@v3` as of `AS_OF` (default now). It SHALL use only rows with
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

Each build SHALL write the dataset under `<offline dir>/datasets/als_interactions/v3/as_of=<as_of>.parquet` and a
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

### Requirement: Recsys trains only from a governed dataset and records its lineage

The recsys ALS job SHALL read its interactions only from a governed dataset: `DATASET_PATH`, or the latest snapshot
under `DATASET_DIR`. It SHALL use the dataset's `weight` as given. It SHALL exit non-zero, naming the dataset setting,
when no dataset exists. It SHALL never read raw tracking events. Every model it registers SHALL record in
`parameters.dataset` the dataset name, its version, its `as_of` and its file SHA-256.

#### Scenario: A trained model names its dataset

- **WHEN** the dataset is built and the recsys ALS job runs on it
- **THEN** the model the job registered records `als_interactions`, version 3, the dataset's `as_of` and the file SHA-256
  from its manifest
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_dataset.py` `test_manifest_sha_matches_file`; `contexts/ai/recsys/tests/test_dataset.py` `test_lineage_is_copied_from_the_manifest`; `contexts/ai/recsys/tests/test_pipeline_eval_registry.py` `test_pipeline_evaluates_and_promotes_initial_model`; `contexts/ai/recsys/tests/test_featurestore_dataset_contract.py` `test_resolves_the_featurestore_golden`

#### Scenario: Recsys refuses to train without a dataset

- **WHEN** the recsys ALS job starts with `DATASET_DIR` pointing at an empty directory
- **THEN** it exits non-zero, its log names `DATASET_DIR`, and no model is registered
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_dataset.py` `test_main_exits_2_naming_dataset_dir_and_registers_nothing`

### Requirement: The ranking training dataset is built point-in-time from impressions

`python -m featurestore dataset` SHALL also build `rank_training@v2`: one row per (`impression_id`, `listing_id`) of an
`impression` event in the `DATASET_WINDOW_DAYS` before `AS_OF`, with the user's `user_key`, the impression's `position`, its
`occurred_at`, and a `label`: 2 if an `add_to_cart` event carrying the same `impression_id` and `listing_id` occurred at or
after the impression, else 1 if a `click` did, else 0. Impressions without an `impression_id` or a `user_key` are not rows.
Only consented events (capability `recommendations`) up to `AS_OF` count, and the manifest and file follow the other datasets (`rank_training/v2/as_of=<stamp>`). The buyers in the scenarios agreed to personalisation unless a scenario says otherwise.

#### Scenario: A clicked impression becomes a positive training row

- **WHEN** a buyer is shown listings in one recommendation row and clicks one of them with the same impressionId, the export cycle completes, and the dataset job runs
- **THEN** rank_training@v2 has a row for that buyer, impression and listing with label 1
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_rank_dataset.py` `test_columns_types_and_the_three_labels`; `contexts/ai/featurestore/tests/test_rank_dataset.py` `test_outcomes_need_the_same_impression_id_and_listing_and_must_not_precede_it`

#### Scenario: An add-to-cart is a stronger positive than a click

- **WHEN** the buyer adds another listing of that row to the cart with the same impressionId, the export cycle completes, and the dataset job runs
- **THEN** rank_training@v2 has a row for that listing with label 2
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_rank_dataset.py` `test_add_to_cart_beats_a_click_on_the_same_impression`

#### Scenario: An impression without a click is a negative row

- **WHEN** a third listing of that row is never clicked
- **THEN** rank_training@v2 has a row for it with label 0 and the row's position
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_rank_dataset.py` `test_columns_types_and_the_three_labels`

#### Scenario: Impressions after AS_OF are not in the ranking dataset

- **WHEN** the events hold one impression before AS_OF and one after it, and the dataset job runs with that AS_OF
- **THEN** rank_training@v2 has a row for the first and none for the second
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_rank_dataset.py` `test_impressions_after_as_of_or_outside_the_window_are_not_rows`
