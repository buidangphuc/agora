## MODIFIED Requirements

### Requirement: The batch run trains a GBDT ranker on governed impressions

When `ENABLE_GBDT` is true the recsys run SHALL train a gradient-boosted decision tree ranker with a LambdaRank objective on
the `rank_training@v2` dataset (`RANK_DATASET_PATH`, or the latest snapshot under `RANK_DATASET_DIR`), grouped by impression.
Each row's features SHALL come from the featurestore offline snapshots (`item_popularity@v2`, `item_attributes@v1`) with the
latest `as_of` not after the row's impression time, in the single order of `RANKING_FEATURES`; a missing or null value SHALL
be 0. A row with no such `item_popularity` snapshot SHALL be dropped and counted. With no dataset or no `item_popularity`
snapshot the run SHALL exit 2 before Spark starts, naming `RANK_DATASET_DIR` or `ITEM_FEATURES_DIR`, and register nothing.
With `ENABLE_GBDT` false the run SHALL be exactly as before.

#### Scenario: The trainer learns from clicks and beats the fixed-weight baseline

- **WHEN** the recsys job runs with the GBDT stage enabled over a ranking dataset whose clicks depend on item price
- **THEN** the run summary reports the GBDT candidate as promoted with an `ndcg@10` greater than the `baseline_ndcg@10` of the fixed-weight ranker
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_stage.py` `test_the_trainer_learns_the_price_signal_and_beats_the_fixed_weight_baseline`

#### Scenario: The model's feature list is the serving contract

- **WHEN** the GBDT stage publishes its artifact
- **THEN** the artifact lists the features `item_popularity.views_7d`, `item_popularity.clicks_7d`, `item_popularity.add_to_cart_7d`, `item_popularity.favorites_current`, `item_popularity.review_count`, `item_popularity.avg_rating`, `item_popularity.ctr_7d` and `item_attributes.price`, in that order, with the view versions
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_contract.py` `test_the_list_is_the_item_popularity_features_in_registry_order_then_price`

#### Scenario: Each training row records where its CTR came from

- **WHEN** the GBDT stage runs with a path set for the training rows
- **THEN** every row records a `ctr_source` of `debiased` or `fallback`, both occur, and the model's metadata counts each
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_stage.py` `test_the_model_records_its_lineage_rows_and_ctr_sources`, `contexts/ai/recsys/tests/test_ranker_stage.py` `test_both_ctr_sources_occur_when_some_items_are_rare`

#### Scenario: Evaluation uses a temporal holdout

- **WHEN** the GBDT stage evaluates its candidate
- **THEN** the model's metadata records an evaluation protocol, a cutoff, and that every held-out impression is later than every training impression
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_stage.py` `test_the_holdout_is_strictly_later_than_training`

#### Scenario: A missing ranking dataset stops the run

- **WHEN** the recsys job runs with the GBDT stage enabled and no ranking dataset
- **THEN** it exits 2, its log names RANK_DATASET_DIR, and no model is registered
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_gbdt.py` `test_a_missing_ranking_dataset_stops_the_run_before_anything_is_registered`

#### Scenario: A disabled trainer leaves the run unchanged

- **WHEN** the recsys job runs without enabling the GBDT stage
- **THEN** the summary has no GBDT entry and the generation has no ranker artifact
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_pipeline_gbdt.py` `test_disabled_trainer_leaves_the_run_unchanged`
