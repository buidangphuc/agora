## ADDED Requirements

### Requirement: Every per-user recommendation input uses consented activity only

The consent rule of "Training interactions exclude events without personalisation consent" SHALL hold for every per-user
input of recommendations: the datasets `als_interactions` and `rank_training` and the views `user_activity` and
`user_preferences`.

The same boundary SHALL apply to every other record of the user in such an input: a favourite, a follow, a review or a
paid order counts only when the user has a consented event and the record is after the user's latest denied event. A user
without a consented event SHALL have no row in a per-user view or dataset. Favourites and follows older than 13 months SHALL
NOT count in `user_activity`, so that deleting an old denied event cannot bring back what it excluded.

recsys SHALL train only on these definitions: every default path of its configuration SHALL name a definition that the
featurestore registry holds, and every per-user one SHALL apply this rule. Per-listing totals (`item_popularity`,
`item_attributes`) carry no user key and SHALL NOT be filtered by consent.

#### Scenario: A buyer who refused personalisation has no user features

- **WHEN** a buyer who refused personalisation views and favourites a listing and pays one order, the export cycle completes, and the materialisation and dataset jobs run
- **THEN** that buyer has no online `user_activity@v3` or `user_preferences@v2` row and no `als_interactions@v3` row
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_consent_filter.py` `test_denied_buyer_has_no_user_feature_row`, `contexts/ai/featurestore/tests/test_consent_filter.py` `test_withdrawn_buyer_has_no_user_feature_row`

#### Scenario: A buyer who agreed again has features from later activity only

- **WHEN** a buyer views, favourites, follows and orders, then refuses personalisation, then agrees again and does the same on another listing
- **THEN** each count in the buyer's `user_activity@v3` row is 1 and `user_preferences@v2` names only the category of the second listing
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_consent_filter.py` `test_buyer_who_agreed_again_keeps_only_later_user_features`

#### Scenario: A buyer without a consented event has no user features

- **WHEN** a buyer has a favourite, a follow and a paid order, and either no tracking event or only events with a null consent or `consent_version` 0
- **THEN** that buyer has no row in `user_activity@v3` and `user_preferences@v2`
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_consent_filter.py` `test_activity_without_a_consented_event_gives_no_user_feature_row`

#### Scenario: Old favourites and follows do not count

- **WHEN** a consented buyer has one favourite and one follow made 13 months before `AS_OF`, and one of each made an hour later
- **THEN** the buyer's `favorites_current` and `follows_current` are 1
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_consent_filter.py` `test_favourites_and_follows_older_than_13_months_do_not_count`

#### Scenario: A default path without the consent rule is refused

- **WHEN** a default path of the recsys configuration names a definition that is missing from the registry, or a per-user one without the consent rule
- **THEN** the recsys test suite fails naming the setting
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_config.py` `test_default_paths_name_registered_sources_and_users_need_consent`

## MODIFIED Requirements

### Requirement: Batch pipeline produces two-tower vectors

The offline recommendation pipeline SHALL, when the two-tower stage is enabled, train the
two-tower model and load its item vectors into a dedicated vector-store collection named for the run's generation
(`<QDRANT_TWO_TOWER_COLLECTION>__<model_version>`) as part of the same run that produces ALS factors, when the `recsys-two-tower` candidate is evaluated `promotable` (a rejected candidate leaves the generation without a two-tower collection). The collection SHALL
be written before the serving pointer moves, so a generation is complete or not visible. The run summary SHALL report the
number of items indexed.

The stage SHALL read only governed inputs: the catalogue and item features from the latest `item_popularity@v2`
featurestore snapshot, user features from the latest `user_activity@v3` snapshot, and the training pairs from the run's own
`als_interactions` dataset. With no snapshot the run SHALL exit 2 before Spark starts and register nothing. Item category and
price are not in those views yet; the towers read them as 0 and nothing substitutes a constant.

The towers SHALL be trained (in-batch softmax over the dataset's pairs) and the run summary SHALL report the first and last
epoch loss. A vector that is all zeros or not finite SHALL NOT be written to the vector store; it SHALL be counted in the
summary, and when no usable vector remains the stage SHALL fail, mark the candidate rejected in the registry and publish nothing.

_Migration note (recsys-auto-train): the two-tower stage is now evaluated on a holdout and gated like ALS (see ADDED requirements); it is no longer published merely because its vectors are non-degenerate._

#### Scenario: Pipeline run indexes two-tower vectors and reports the count

- **WHEN** `pipeline.run()` executes with the two-tower stage enabled over a sample catalog
- **THEN** the returned summary contains `two_tower_items` greater than zero
- **AND** the vector-store loader received that many points in the two-tower collection
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_enabled_stage_indexes_a_cold_item_with_the_run_generation`

#### Scenario: Two-tower vectors carry the run generation

- **WHEN** the two-tower stage loads vectors during a run
- **THEN** every loaded point carries the run's `model_version`
- **AND** points from earlier generations are pruned
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_earlier_generations_are_pruned`

#### Scenario: Cold-start item receives a vector that ALS cannot produce

- **WHEN** the catalog contains an item with no recorded interactions
- **THEN** that item has a two-tower vector after the run
- **AND** that item has no ALS factor
- **AND** that vector is non-zero and differs from the vector of an item with different recorded features
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_enabled_stage_indexes_a_cold_item_with_the_run_generation`

#### Scenario: A run trains the towers on the dataset's pairs

- **WHEN** the two-tower stage runs over a dataset with interactions
- **THEN** the summary reports a first-epoch and a last-epoch loss, and the model's metadata records the number of pairs,
  the epochs and the feature snapshots (view, version, file, SHA-256) it trained on
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_enabled_stage_indexes_a_cold_item_with_the_run_generation`

#### Scenario: Missing feature snapshots stop the run

- **WHEN** the two-tower stage is enabled and no `item_popularity` snapshot exists
- **THEN** the job exits 2, its log names `ITEM_FEATURES_DIR`, and no model is registered
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_missing_feature_snapshots_stop_the_run_before_anything_is_registered`

#### Scenario: A degenerate vector never reaches the vector store

- **WHEN** the catalog contains an item whose features are all zero and the towers are untrained
- **THEN** the summary counts one refused vector and the two-tower collection has no point for that item
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_a_zero_vector_is_refused_and_never_reaches_qdrant`

### Requirement: The two-tower stage reads item attributes and user preferences

When the two-tower stage is enabled it SHALL also read the latest `item_attributes@v1` snapshot
(`ITEM_ATTRIBUTES_DIR`, or `ITEM_ATTRIBUTES_PATH`) and the latest `user_preferences@v2` snapshot (`USER_PREFERENCES_DIR`,
or `USER_PREFERENCES_PATH`), and feed the towers each item's category and price and each user's preferred categories.
A listing present only in the attribute snapshot SHALL be in the catalogue with no engagement. The category vocabulary
SHALL be built from the snapshot's categories (most frequent first, at most `TWO_TOWER_MAX_CATEGORIES`). The model's
metadata SHALL record both snapshots (view, version, file, SHA-256) and the vocabulary size. With
`TWO_TOWER_REQUIRE_ATTRIBUTES` true and no item attribute snapshot the run SHALL exit 2 naming `ITEM_ATTRIBUTES_DIR`
before Spark starts and register nothing; without it a missing snapshot leaves category, price and preferences at 0 and
the metadata records no attribute snapshot.

#### Scenario: Cold-start items with different categories get different vectors

- **WHEN** the job runs with the two-tower stage enabled over attribute snapshots that hold two listings with no
  engagement and no ALS factor, with different categories and the same price
- **THEN** both have a non-zero two-tower vector and the vectors differ
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_two_tower_attributes.py` `test_cold_items_with_different_categories_embed_differently_and_non_zero`

#### Scenario: The model records the attribute snapshots it trained on

- **WHEN** the job runs with the two-tower stage enabled over attribute and preference snapshots
- **THEN** the model's metadata records item_attributes@v1 and user_preferences@v2 with their file and SHA-256 and the category vocabulary size
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_the_run_records_the_attribute_snapshots_it_trained_on`

#### Scenario: Required attribute snapshots missing stop the run

- **WHEN** the job runs with the two-tower stage enabled, TWO_TOWER_REQUIRE_ATTRIBUTES true and no attribute snapshots
- **THEN** it exits 2, its log names ITEM_ATTRIBUTES_DIR, and no model is registered
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_two_tower_attributes.py` `test_required_attributes_missing_name_the_setting`, `contexts/ai/recsys/tests/test_pipeline_two_tower.py` `test_missing_feature_snapshots_stop_the_run_before_anything_is_registered`

#### Scenario: Without attribute snapshots the stage runs as before

- **WHEN** the job runs with the two-tower stage enabled over popularity and activity snapshots only
- **THEN** it exits 0 and the model's metadata records no attribute snapshot
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_two_tower_attributes.py` `test_without_attributes_those_cold_items_do_not_exist_and_the_stage_is_as_before`
