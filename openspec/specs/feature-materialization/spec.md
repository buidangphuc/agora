# feature-materialization Specification

## Purpose
Defines how featurestore materialises versioned, point-in-time feature views from the warehouse's Parquet
exports into an offline snapshot with a manifest and versioned Redis online keys, and the parity gate between them.

## Requirements

### Requirement: The warehouse exports the feature inputs

When the Parquet export is enabled, `analytics` SHALL write `tracking_events_resolved.parquet`,
`engagement_facts.parquet` and `order_facts.parquet` beside `tracking_events.parquet` on every export cycle. Each file
SHALL be replaced atomically, so a reader never sees a partial file.

#### Scenario: A tracked view reaches the resolved export

- **WHEN** a visitor posts a view of a unique listing and the next export cycle completes
- **THEN** `tracking_events_resolved.parquet` on the analytics volume contains that listing with a `user_key`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestExportRelationWritesReadableParquetForTablesAndViews`; `contexts/analytics/analytics/internal/export/export_test.go` `TestCycle_WritesEveryFileBesideTheTrackingFile`

### Requirement: Features are materialised from a versioned registry, as of a point in time

`python -m featurestore materialize` SHALL compute every feature view declared in the registry as of `AS_OF` (default:
now). The registry SHALL declare `user_activity@v4` and `item_popularity@v3`.
- `user_activity@v4`, per `user_key`, from consented activity only (capability `recommendations`):
  - views, clicks and add-to-carts in the 7 days before `AS_OF`;
  - current favourites;
  - current follows;
  - `paid_orders_30d`: the number of distinct sales (paid online, or a completed cash order) whose `buyer_id` is the user, with `occurred_at` in the 30 days
    before `AS_OF` (after `AS_OF` minus 30 days, up to and including `AS_OF`), 0 when there are none. An order line without a `buyer_id` SHALL count for no user.
- `item_popularity@v3`, per listing:
  - views, clicks and add-to-carts in the 7 days before `AS_OF`;
  - current favourite count;
  - count of the reviews that are not hidden;
  - average rating of those reviews;
  - 7-day click-through rate (clicks over impressions, 0 without impressions).

The registry SHALL hold one version of each view and dataset, except `item_attributes`, whose two versions are both in use. A
definition that a new version replaces SHALL be deleted with its SQL and its lock entry. The job SHALL exit with a configuration error naming the
column if `order_facts.parquet` has no `buyer_id`. Only rows with `ingested_at` at or before `AS_OF` SHALL be used (order
facts: `occurred_at` at or before `AS_OF`). The buyers in the scenarios agreed to personalisation unless a scenario says otherwise.

#### Scenario: A buyer's activity becomes features

- **WHEN** a new buyer views a listing three times and favourites it, the export cycle completes, and the
  materialisation job runs
- **THEN** the online features of that buyer under `user_activity@v4` have 3 views in the last 7 days and 1 current
  favourite, and the listing's `item_popularity@v3` features have at least 3 views and at least 1 current favourite
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_user_activity_features_and_windows`; `contexts/ai/featurestore/tests/test_materialize.py` `test_item_popularity_features`; `contexts/ai/featurestore/tests/test_materialize.py` `test_snapshot_manifest_and_online`; `contexts/analytics/analytics/internal/export/schema_contract_test.go` `TestExportSchemasMatchTheGolden`; `contexts/ai/featurestore/tests/test_export_contract.py` `test_fixture_schemas_equal_the_analytics_golden`

#### Scenario: Events after AS_OF are not used

- **WHEN** the job runs with `AS_OF` set to a time just before a new buyer's first event
- **THEN** that buyer has no `user_activity@v4` row in the offline snapshot of that run
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_as_of_excludes_later_rows`

#### Scenario: A paid order becomes a user feature

- **WHEN** a new buyer who agreed to personalisation views a listing and pays one order, the export cycle completes, and the materialisation job runs
- **THEN** the online `paid_orders_30d` of that buyer under `user_activity@v4` is 1
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_export_contract.py` `test_materialize_reads_files_in_the_exported_schema`; `contexts/ai/featurestore/tests/test_materialize.py` `test_paid_orders_30d_counts_distinct_orders_not_lines`; `contexts/ai/featurestore/tests/test_consent_filter.py` `test_denied_buyer_has_no_user_feature_row`

#### Scenario: Only orders in the 30 days before AS_OF count

- **WHEN** a user has paid orders 31 days, 29 days and 1 day before `AS_OF` and one after `AS_OF`, and the job runs
- **THEN** the user's `paid_orders_30d` is 2
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_paid_orders_30d_window_edges_and_future`, `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestOrderFactsParquetExportHasBuyerColumn`

#### Scenario: A multi-line order counts once

- **WHEN** a user has one paid order with three lines and one paid order with one line within the window, and the job runs
- **THEN** the user's `paid_orders_30d` is 2
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_paid_orders_30d_counts_distinct_orders_not_lines`

#### Scenario: An order without a buyer counts for nobody

- **WHEN** the order facts hold a paid order line with no `buyer_id`, and the job runs
- **THEN** no `user_activity@v4` row has a `paid_orders_30d` that includes that order
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_order_without_buyer_counts_for_nobody`

#### Scenario: A replaced definition is gone

- **WHEN** the registry and its lock file are read
- **THEN** each name has one version, except `item_attributes` with versions 1 and 2, and the lock file names no missing definition
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_each_definition_has_one_locked_version`

#### Scenario: Cash sales: A completed cash order becomes a user feature
- **WHEN** `order_facts.parquet` holds a cash sale of a buyer, completed 3 days ago and placed 8 days ago, and in another run has no column `ordered_at`
- **THEN** `paid_orders_30d` is 1 in both runs
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_a_completed_cash_order_counts_as_a_paid_order`

### Requirement: Each run writes an offline snapshot and a manifest

Each run SHALL write one `manifest.json` under `<offline dir>/runs/<as_of>/`, except a refused repeat of an accepted `as_of`: it SHALL leave the accepted `manifest.json` unchanged and write its own manifest as `refused.json` beside it, which the next accepted run of that `as_of` removes. A run whose row counts are accepted SHALL also write one Parquet snapshot per view and version under
`<offline dir>/<view>/v<version>/as_of=<as_of>.parquet`. A refused run SHALL NOT put any file in a view directory, and the `snapshot` of each view in its manifest SHALL be null. The manifest SHALL record:
- `as_of`;
- the row count per view;
- the SHA-256 of each view's SQL definition;
- the input watermark, which is the latest `ingested_at` read.

Snapshots of earlier runs SHALL be kept.

#### Scenario: A run leaves a snapshot and a manifest

- **WHEN** the materialisation job runs twice with different `AS_OF` values
- **THEN** two snapshots exist for each view, and each manifest names its `as_of`, a positive row count and a 64-hex
  definition hash
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_snapshot_manifest_and_online`, `contexts/ai/featurestore/tests/test_materialize.py` `test_two_runs_keep_both_snapshots`

### Requirement: Online features are versioned and carry their freshness

The job SHALL write each entity's features to Redis under `fs:<view>:v<version>:<entity_id>` as JSON, with
`FEATURESTORE_ONLINE_TTL_SECONDS`. After every entity is written, it SHALL set `fs:<view>:current` to the version and
`fs:<view>:meta` to the run's `as_of`, `materialized_at` and input watermark.

#### Scenario: The online store says how fresh it is

- **WHEN** the materialisation job finishes
- **THEN** `fs:user_activity:current` is "3" and `fs:user_activity:meta` carries the run's `as_of` and an input
  watermark no later than it
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_snapshot_manifest_and_online`

### Requirement: Online and offline features agree, or the run fails

After writing, the job SHALL compare the online values of a sample of `FEATURESTORE_PARITY_SAMPLE` entities per view
against that run's offline snapshot, and SHALL exit non-zero, naming the mismatching entities, if any value differs.
`python -m featurestore parity` SHALL run the same comparison against the latest snapshot without materialising.

#### Scenario: A tampered online value fails the parity check

- **WHEN** after a run, one buyer's `user_activity@v4` online view count is overwritten with a different value, and
  `python -m featurestore parity` runs
- **THEN** the command exits non-zero and its output names that buyer
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_parity_ok_then_tampered_exits_3`

#### Scenario: A tampered order count fails the parity check

- **WHEN** after a run, one buyer's `user_activity@v4` online `paid_orders_30d` is overwritten with a different value,
  and `python -m featurestore parity` runs
- **THEN** the command exits non-zero and its output names that buyer and `paid_orders_30d`
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_tampered_paid_orders_fails_parity`

### Requirement: A refused run is invisible to readers

`materialize` SHALL decide whether the row counts are refused before it publishes anything. A refused run SHALL write only its manifest: no snapshot, no online key, no online deletion and no `current` or `meta` pointer. Readers that take the latest snapshot SHALL therefore resolve the last accepted run. The online keys of the last accepted run keep their remaining TTL; a refused run does not extend it.

#### Scenario: Recsys resolves the last accepted snapshot after a refused run

- **WHEN** one run is accepted, the next run is refused for a sharp drop or for empty required views, and recsys resolves its feature and attribute snapshots
- **THEN** it resolves the snapshots of the accepted run
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_recsys_resolves_the_accepted_snapshot_after_a_refused_run`

#### Scenario: A refused run publishes nothing

- **WHEN** a run is refused, with or without an earlier accepted run
- **THEN** the view directories and every `fs:*` key are exactly as before, and the manifest is marked `row_counts_refused` with null snapshots
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_publishes_no_file_and_no_online_key`, `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_a_first_run_that_is_refused_leaves_nothing_to_read`

#### Scenario: Accepting a refused drop publishes it

- **WHEN** a refused run is repeated with the same `AS_OF` and `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** its snapshots are the latest ones and the online keys of users absent from it are gone
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_an_accepted_run_after_a_refused_one_is_published`

### Requirement: An empty or sharply smaller view fails parity

`materialize` SHALL check the row counts of its manifest, and `python -m featurestore parity` SHALL check those of the latest manifest, `refused.json` included. Both SHALL exit 3, naming the view, its rows and the previous rows, when:
- `item_popularity` has zero rows;
- a view that is not keyed by `user_key` has lost more than `FEATURESTORE_MAX_ROW_DROP_PCT` percent (default 50, an integer from 0 to 100) of the rows it had in the previous manifest. A drop of exactly that percentage passes, and 100 turns this check off.

A view keyed by `user_key` SHALL NOT refuse a run, whatever its row count: it is correct for it to be empty when nobody consents, and a
wave of withdrawals must not keep the online keys of those users. A broken export is therefore refused only when
it also affects the rows of an item view. When an accepted run leaves a view keyed by `user_key` with no rows and the previous
manifest had some, `materialize` SHALL print a warning to stderr that names the view and the previous rows.

The previous manifest is the one with the greatest `as_of` before the checked run whose row counts were not refused. A refused run SHALL be marked `row_counts_refused` in its manifest and SHALL record its refusals there, and `parity` SHALL repeat the recorded refusals. A retry SHALL be compared with the last accepted run, also when the refused run died before it wrote its manifest. The manifest SHALL record the threshold of its run as `max_row_drop_pct`, and `parity` SHALL use that threshold; a manifest without it is judged by the environment. A view version with no rows in the previous manifest has no drop check. A `FEATURESTORE_MAX_ROW_DROP_PCT` outside the range SHALL exit 2.

#### Scenario: An empty export fails the run

- **WHEN** the inputs exist but hold no rows, and the job runs
- **THEN** it exits 3 naming `item_popularity` with 0 rows and no view keyed by `user_key`, and does not print `parity ok`
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_an_empty_export_fails_parity`, `contexts/ai/featurestore/tests/test_row_counts.py` `test_one_empty_required_view_fails_parity`

#### Scenario: The parity command refuses an empty required view

- **WHEN** the latest manifest records 0 rows for `item_popularity` and `python -m featurestore parity` runs
- **THEN** it exits 3
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_the_parity_command_refuses_a_manifest_with_an_empty_required_view`

#### Scenario: A sharp drop against the previous run fails parity

- **WHEN** one run has 10 `item_popularity` rows and the next has 4
- **THEN** the second run exits 3 naming the view, 4 rows and 10 previous rows, while a run with 5 rows passes
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_sharp_drop_against_the_previous_manifest_fails_parity`, `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_drop_at_the_threshold_passes`

#### Scenario: A retry does not accept a refused drop

- **WHEN** a run was refused for a sharp drop and the job runs again on the same inputs with a later `AS_OF`
- **THEN** it exits 3 again
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_retry_is_not_compared_with_the_refused_run`

#### Scenario: A refused repeat keeps the accepted baseline

- **WHEN** a run with 10 `item_popularity` rows is accepted, the same `AS_OF` is run again on an empty export, and a later `AS_OF` has 2 rows
- **THEN** the repeat exits 3 and leaves the accepted manifest unchanged, `parity` exits 3 until the `AS_OF` is accepted again, and the later run exits 3 naming 10 previous rows
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_a_refused_repeat_keeps_the_accepted_manifest_as_the_baseline`, `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_an_accepted_repeat_clears_the_refusal_beside_its_manifest`

#### Scenario: A shrunken run that dies is not a baseline

- **WHEN** a run with a sharp drop dies while writing its manifest, or runs while Redis is down, and the job runs again on the same inputs with a later `AS_OF`
- **THEN** no snapshot of the first of these runs exists and the second exits 3
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_shrunken_run_that_dies_writing_its_manifest_is_not_a_baseline`, `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_does_not_need_redis_and_is_not_a_baseline`

#### Scenario: Parity agrees with the run it checks

- **WHEN** a run accepted a drop with `FEATURESTORE_MAX_ROW_DROP_PCT=100` and `python -m featurestore parity` runs with the default threshold
- **THEN** it exits 0, while on a run refused for the same drop it exits 3 with the refusal lines of that run
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_parity_on_an_accepted_drop_passes_with_the_default_threshold`, `contexts/ai/featurestore/tests/test_row_counts.py` `test_parity_on_a_refused_drop_still_fails`, `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_parity_repeats_the_refusal_of_the_run`

#### Scenario: An operator accepts a real drop

- **WHEN** the refused run is repeated with `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** it exits 0 and later runs with the default threshold are compared with it
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_raised_threshold_accepts_the_drop_and_becomes_the_baseline`

#### Scenario: A run after every user withdrew is accepted

- **WHEN** one run has per-user rows for 10 users, each of them then refuses personalisation, and the job runs again
- **THEN** the second run exits 0, no online key of those users is left in `user_activity` and `user_preferences`, and the item keys are still there
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_run_after_every_user_withdrew_is_accepted_and_deletes_their_keys`

#### Scenario: A user view that becomes empty is reported

- **WHEN** one run has per-user rows for 10 users, the next export has no consent columns or no user keys but the same item rows, and the job runs again
- **THEN** the second run exits 0, deletes the online keys of those users, and prints to stderr that `user_activity@v4` and `user_preferences@v2` have no rows and had 10
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_user_view_that_becomes_empty_is_accepted_with_a_warning`

### Requirement: Corrections of a sale are not purchases

The feature store SHALL read only the rows of `order_facts.parquet` with status `PAID`. A `CANCELLED` or `REFUNDED` row carries the
time of the sale, so it SHALL NOT change a feature or a dataset: a run with an `AS_OF` before the cancel would otherwise know
the future.

#### Scenario: Net order facts: A correction row leaves the features unchanged
- **WHEN** the job runs over an export with a paid order and again after a CANCELLED and a REFUNDED row were added to it
- **THEN** every feature row is the same in both runs and a correction row is not counted as an order
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_order_corrections.py` `test_correction_rows_leave_the_features_unchanged`
