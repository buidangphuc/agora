## MODIFIED Requirements

### Requirement: Features are materialised from a versioned registry, as of a point in time

`python -m featurestore materialize` SHALL compute every feature view declared in the registry as of `AS_OF` (default:
now). The registry SHALL declare `user_activity@v3` and `item_popularity@v3`.
- `user_activity@v3`, per `user_key`, from consented activity only (capability `recommendations`):
  - views, clicks and add-to-carts in the 7 days before `AS_OF`;
  - current favourites;
  - current follows;
  - `paid_orders_30d`: the number of distinct paid orders whose `buyer_id` is the user, with `occurred_at` in the 30 days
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
- **THEN** the online features of that buyer under `user_activity@v3` have 3 views in the last 7 days and 1 current
  favourite, and the listing's `item_popularity@v3` features have at least 3 views and at least 1 current favourite
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_user_activity_features_and_windows`; `contexts/ai/featurestore/tests/test_materialize.py` `test_item_popularity_features`; `contexts/ai/featurestore/tests/test_materialize.py` `test_snapshot_manifest_and_online`; `contexts/analytics/analytics/internal/export/schema_contract_test.go` `TestExportSchemasMatchTheGolden`; `contexts/ai/featurestore/tests/test_export_contract.py` `test_fixture_schemas_equal_the_analytics_golden`

#### Scenario: Events after AS_OF are not used

- **WHEN** the job runs with `AS_OF` set to a time just before a new buyer's first event
- **THEN** that buyer has no `user_activity@v3` row in the offline snapshot of that run
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_as_of_excludes_later_rows`

#### Scenario: A paid order becomes a user feature

- **WHEN** a new buyer who agreed to personalisation views a listing and pays one order, the export cycle completes, and the materialisation job runs
- **THEN** the online `paid_orders_30d` of that buyer under `user_activity@v3` is 1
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
- **THEN** no `user_activity@v3` row has a `paid_orders_30d` that includes that order
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_materialize.py` `test_order_without_buyer_counts_for_nobody`

#### Scenario: A replaced definition is gone

- **WHEN** the registry and its lock file are read
- **THEN** each name has one version, except `item_attributes` with versions 1 and 2, and the lock file names no missing definition
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_hidden_review_exclusion.py` `test_each_definition_has_one_locked_version`
