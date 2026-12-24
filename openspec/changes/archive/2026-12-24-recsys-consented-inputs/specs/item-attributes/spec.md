## MODIFIED Requirements

### Requirement: Attribute views are materialised from the listing export

The registry SHALL declare `item_attributes@v1` and `user_preferences@v2`, computed as of `AS_OF` and written to the
offline snapshot and to versioned online keys with the same manifest, freshness and parity rules as the other views.
- `item_attributes@v1`, per listing: `seller_id`, `category_id`, `price`. A listing whose latest recorded change is after
  `AS_OF` SHALL NOT appear. An attribute that is unknown is null, never a substituted constant.
- `user_preferences@v2`, per `user_key`: `preferred_categories`, the up to three categories with the highest weighted
  count of the user's consented views (1), clicks (2) and add-to-carts (5) on listings with a known category in the 30 days before
  `AS_OF`, ordered by weight descending then name, joined by a comma. A user with no such interaction has no row.

When `listing_sellers.parquet` does not exist the job SHALL warn and both views SHALL be empty (the other views are
unaffected); the run then fails parity when the previous manifest has rows for them. When it exists without `category_id` or `price` the job SHALL exit 2 naming the column. The buyers in the scenarios agreed to personalisation unless a scenario says otherwise.

#### Scenario: A listing's attributes become item features

- **WHEN** a seller creates a listing with a category and a price, the export cycle completes, and the materialisation
  job runs
- **THEN** the online features of that listing under item_attributes@v1 carry that category and price and the seller

#### Scenario: A buyer's preferred categories follow their interactions

- **WHEN** a buyer views a listing of category A three times and a listing of category B once, the export cycle completes,
  and the materialisation job runs
- **THEN** the online preferred_categories of that buyer under user_preferences@v2 is "A,B"
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_item_attributes.py` `test_preferred_categories_are_the_top_three_by_weighted_interactions`, `contexts/ai/featurestore/tests/test_item_attributes.py` `test_online_values_and_parity`

#### Scenario: A listing changed after AS_OF is not in the snapshot

- **WHEN** the listing export holds one listing last changed before AS_OF and one changed after it, and the job runs
- **THEN** the item_attributes@v1 snapshot has a row for the first and none for the second
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_item_attributes.py` `test_listing_changed_after_as_of_is_not_in_the_snapshot`

#### Scenario: A tampered attribute fails the parity check

- **WHEN** after a run, one listing's item_attributes@v1 online category is overwritten with a different value, and
  python -m featurestore parity runs
- **THEN** the command exits non-zero and its output names that listing and category_id
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_item_attributes.py` `test_online_values_and_parity`

#### Scenario: Without a listing export the attribute views are empty

- **WHEN** the job runs over inputs without listing_sellers.parquet and no earlier run has rows for the attribute views
- **THEN** it exits 0 with a warning naming the file, and the item_attributes@v1 and user_preferences@v2 snapshots have no rows
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_item_attributes.py` `test_missing_listing_export_gives_empty_views_and_a_warning`

#### Scenario: A listing export that disappears fails the run

- **WHEN** a run had item_attributes@v2 rows and the next run finds no listing_sellers.parquet
- **THEN** it exits 3 naming item_attributes@v2 with 0 rows and the previous row count
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_row_counts.py` `test_a_listing_export_that_disappears_fails_parity`

#### Scenario: A listing export without the new columns stops the run

- **WHEN** the job runs over a listing_sellers.parquet that has no category_id column
- **THEN** it exits 2 and its output names category_id
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_item_attributes.py` `test_listing_export_without_the_new_columns_exits_2`
